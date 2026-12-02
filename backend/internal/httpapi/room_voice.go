package httpapi

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/ppp16bit/descompila/backend/internal/rooms"
	"golang.org/x/time/rate"
)

const (
	voiceProtocol     = "caminho-voice-v1"
	voiceMessageLimit = 24 << 10
	voicePingInterval = 15 * time.Second
	voiceReadTimeout  = 45 * time.Second
	voiceWriteTimeout = 5 * time.Second
	voiceAccessEnded  = 4001
	voiceCallFull     = 4408
)

type voiceRequest struct {
	Type         string             `json:"type"`
	MicrophoneOn *bool              `json:"microphoneOn"`
	AudioOn      *bool              `json:"audioOn"`
	To           string             `json:"to"`
	Signal       *rooms.VoiceSignal `json:"signal"`
}

func (r voiceRequest) valid() bool {
	switch r.Type {
	case "microphone":
		return r.MicrophoneOn != nil && r.AudioOn == nil && r.To == "" && r.Signal == nil
	case "audio":
		return r.AudioOn != nil && r.MicrophoneOn == nil && r.To == "" && r.Signal == nil
	case "signal":
		if r.MicrophoneOn != nil || r.AudioOn != nil || len(r.To) != 32 || r.Signal == nil {
			return false
		}
		switch r.Signal.Type {
		case "offer", "answer":
			return r.Signal.Candidate == nil && validVoiceSDP(r.Signal.SDP)
		case "candidate":
			c := r.Signal.Candidate
			return r.Signal.SDP == "" && c != nil && len(c.Candidate) <= 2048 &&
				(c.SDPMid == nil || len(*c.SDPMid) <= 64) &&
				(c.UsernameFragment == nil || len(*c.UsernameFragment) <= 256)
		}
	}
	return false
}

func validVoiceSDP(sdp string) bool {
	if len(sdp) > 16<<10 || !strings.HasPrefix(sdp, "v=0") {
		return false
	}
	media := 0
	for line := range strings.SplitSeq(sdp, "\n") {
		if strings.HasPrefix(line, "m=") {
			if !strings.HasPrefix(line, "m=audio ") {
				return false
			}
			media++
		}
	}
	return media == 1
}

func RegisterRoomVoice(mux *http.ServeMux, manager *rooms.Manager, service *identity.Service, options IdentityOptions, ice VoiceICE) {
	accounts := &identityHTTP{service: service, options: options}
	registerRoomVoicePhotos(mux, manager, accounts)
	upgrader := websocket.Upgrader{
		HandshakeTimeout: voiceWriteTimeout,
		CheckOrigin:      accounts.sameOrigin,
		Subprotocols:     []string{voiceProtocol},
	}
	mux.HandleFunc("GET /api/rooms-voice/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !accounts.sameOrigin(r) {
			writeError(w, http.StatusForbidden, "cross_origin_request", "Use a mesma origem da plataforma para entrar na chamada.")
			return
		}
		var protocol bool
		var token string
		for _, p := range websocket.Subprotocols(r) {
			switch {
			case p == voiceProtocol:
				protocol = true
			case strings.HasPrefix(p, "resume."):
				if token != "" {
					writeRoomError(w, rooms.ErrCredential)
					return
				}
				token = strings.TrimPrefix(p, "resume.")
			}
		}
		if !protocol || len(token) != 64 {
			writeRoomError(w, rooms.ErrCredential)
			return
		}
		user, bound, ok := accounts.roomUser(w, r, manager, token)
		if !ok {
			return
		}
		var userID string
		var checkSession func() error
		if user != nil {
			userID = user.ID
			if bound {
				checkSession = accounts.sessionCheck(r, user.ID)
			}
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		peer, err := manager.JoinVoice(r.PathValue("id"), token, userID)
		if err != nil {
			code := voiceAccessEnded
			switch {
			case errors.Is(err, rooms.ErrVoiceFull):
				code = voiceCallFull
			case errors.Is(err, rooms.ErrLimit):
				code = websocket.CloseTryAgainLater
			}
			closeVoiceSocket(conn, code)
			return
		}
		serveVoiceSocket(conn, manager, peer, checkSession, ice)
	})
}

func closeVoiceSocket(conn *websocket.Conn, code int) {
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, ""), time.Now().Add(time.Second))
}

func serveVoiceSocket(conn *websocket.Conn, manager *rooms.Manager, peer *rooms.VoicePeer, checkSession func() error, ice VoiceICE) {
	defer manager.ReleaseVoice(peer)
	conn.SetReadLimit(voiceMessageLimit)
	_ = conn.SetReadDeadline(time.Now().Add(voiceReadTimeout))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(voiceReadTimeout)) })

	readResult := make(chan int, 1)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		readResult <- readVoiceSocket(conn, manager, peer)
	}()
	defer func() {
		_ = conn.Close()
		<-readDone
	}()
	write := func(value any) error {
		_ = conn.SetWriteDeadline(time.Now().Add(voiceWriteTimeout))
		return conn.WriteJSON(value)
	}
	if err := write(struct {
		Type        string           `json:"type"`
		SelfID      string           `json:"selfId"`
		ICE         []voiceICEServer `json:"iceServers"`
		AudioStatus bool             `json:"audioStatus"`
	}{
		Type: "joined", SelfID: peer.ID(),
		ICE: ice.servers(peer.ID(), time.Now()), AudioStatus: true,
	}); err != nil {
		return
	}

	ticker := time.NewTicker(voicePingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-peer.Done():
			code := voiceAccessEnded
			if peer.Slow() {
				code = websocket.CloseTryAgainLater
			}
			closeVoiceSocket(conn, code)
			return
		case code := <-readResult:
			if code != 0 {
				closeVoiceSocket(conn, code)
			}
			return
		case event := <-peer.Events():
			if write(event) != nil {
				return
			}
		case <-ticker.C:
			if checkSession != nil {
				if err := checkSession(); err != nil {
					code := websocket.CloseTryAgainLater
					if errors.Is(err, identity.ErrSession) {
						code = voiceAccessEnded
					}
					closeVoiceSocket(conn, code)
					return
				}
			}
			if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(voiceWriteTimeout)) != nil ||
				write(map[string]string{"type": "heartbeat"}) != nil {
				return
			}
		}
	}
}

func readVoiceSocket(conn *websocket.Conn, manager *rooms.Manager, peer *rooms.VoicePeer) int {
	limiter := rate.NewLimiter(30, 120) // ICE candidates may arrive together.
	for {
		kind, payload, err := conn.ReadMessage()
		if err != nil {
			return 0
		}
		var request voiceRequest
		if kind != websocket.TextMessage || !limiter.Allow() ||
			decodeSingleJSON(bytes.NewReader(payload), &request) != nil || !request.valid() {
			return websocket.ClosePolicyViolation
		}
		switch request.Type {
		case "signal":
			manager.RelayVoice(peer, request.To, *request.Signal)
		case "microphone":
			manager.SetVoiceMicrophone(peer, *request.MicrophoneOn)
		case "audio":
			manager.SetVoiceAudio(peer, *request.AudioOn)
		}
	}
}
