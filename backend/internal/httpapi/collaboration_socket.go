package httpapi

import (
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
	"golang.org/x/time/rate"
)

// ServeCollaborationSocket is the shared y-websocket transport for the proof
// and managed rooms. The caller admits/reserves the peer before upgrading.
func ServeCollaborationSocket(w http.ResponseWriter, r *http.Request, doc *rooms.Document, peer *rooms.Peer, authenticated bool) {
	serveCollaborationSocket(w, r, doc, peer, authenticated, nil)
}

func serveCollaborationSocket(w http.ResponseWriter, r *http.Request, doc *rooms.Document, peer *rooms.Peer, authenticated bool, checkSession func() error) {
	upgrader := websocket.Upgrader{HandshakeTimeout: 5 * time.Second, CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		return (u.Scheme == "http" || u.Scheme == "https") && (u.Host == r.Host || u.Host == "localhost:5173" || u.Host == "127.0.0.1:5173")
	}}
	if authenticated {
		upgrader.Subprotocols = []string{"caminho-room-v1"}
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(rooms.MaxMessageBytes)
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(60 * time.Second)) })
	writerDone := make(chan struct{})
	watcherDone := make(chan struct{})
	// Close the socket independently of a potentially blocked data writer.
	// A close control frame gets at most one second; Close then unblocks I/O.
	go func() {
		defer close(watcherDone)
		select {
		case <-peer.Done:
		case <-writerDone:
		}
		select {
		case <-peer.Done:
			_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4001, "connection ended"), time.Now().Add(time.Second))
		default:
		}
		_ = conn.Close()
	}()
	go func() {
		defer close(writerDone)
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		var sessionChecks <-chan time.Time
		if checkSession != nil {
			sessionTicker := time.NewTicker(time.Second)
			defer sessionTicker.Stop()
			sessionChecks = sessionTicker.C
		}
		write := func(b []byte) error {
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			return conn.WriteMessage(websocket.BinaryMessage, b)
		}
		for {
			select {
			case <-peer.Done:
				return
			case <-sessionChecks:
				if err := checkSession(); err != nil {
					peer.Stop()
					return
				}
			case b := <-peer.Out:
				if write(b) != nil {
					return
				}
			case <-peer.BoardReady:
				for _, message := range doc.BoardFrames(peer) {
					if write(message) != nil {
						return
					}
				}
			case <-ticker.C:
				if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second)); err != nil {
					return
				}
			}
		}
	}()
	defer func() { peer.Stop(); _ = conn.Close(); <-writerDone; <-watcherDone }()
	limiter := rate.NewLimiter(100, 200)
	for {
		kind, b, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if kind != websocket.BinaryMessage || !limiter.Allow() {
			return
		}
		if checkSession != nil {
			if err := checkSession(); err != nil {
				peer.Stop()
				return
			}
		}
		if err := doc.Receive(peer, b); err != nil {
			_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4409, "invalid message or quota exceeded"), time.Now().Add(time.Second))
			return
		}
	}
}
