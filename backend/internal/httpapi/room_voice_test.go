package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/ppp16bit/descompila/backend/internal/rooms"
)

type receivedVoiceEvent struct {
	rooms.VoiceEvent
	SelfID      string           `json:"selfId"`
	ICEServers  []voiceICEServer `json:"iceServers"`
	AudioStatus bool             `json:"audioStatus"`
}

func nextVoiceEvent(t *testing.T, conn *websocket.Conn) receivedVoiceEvent {
	t.Helper()
	var event receivedVoiceEvent
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := conn.ReadJSON(&event); err != nil {
		t.Fatal(err)
	}
	return event
}

func expectVoiceClose(t *testing.T, conn *websocket.Conn, code int) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, _, err := conn.ReadMessage()
		if err == nil {
			continue
		}
		if !websocket.IsCloseError(err, code) {
			t.Fatalf("expected voice socket to close with %d: %v", code, err)
		}
		return
	}
}

func TestRoomVoiceAdmissionRoutingAndDeparture(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "voice.db"))
	_, a := h.account(t, "Ana", identity.RoleStudent)
	_, b := h.account(t, "Bia", identity.RoleTeacher)
	guest := &http.Client{Timeout: 5 * time.Second}
	options := IdentityOptions{OnSessionEnd: h.rooms.LeaveSession}
	mux := http.NewServeMux()
	RegisterRoomVoice(mux, h.rooms, h.accounts, options, VoiceICE{})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	newRoom := func() roomIdentityDTO {
		return decodeAuthorship[roomIdentityDTO](t, h.call(t, a, "POST", "/api/rooms", "", nil, http.StatusCreated))
	}
	room, otherRoom := newRoom(), newRoom()
	ma := joinChatRoom(t, h, a, room.AccessCode, "Ana")
	mb := joinChatRoom(t, h, b, room.AccessCode, "Bia")
	other := joinChatRoom(t, h, guest, otherRoom.AccessCode, "Lucia")
	dial := func(client *http.Client, membership membershipDTO, origin string, status int) *websocket.Conn {
		t.Helper()
		dialer := websocket.Dialer{
			Jar: client.Jar, HandshakeTimeout: time.Second,
			Subprotocols: []string{voiceProtocol, "resume." + membership.ResumeToken},
		}
		conn, response, err := dialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/rooms-voice/"+membership.RoomID, http.Header{"Origin": []string{origin}})
		if response == nil || response.StatusCode != status {
			t.Fatalf("voice handshake: response=%v error=%v", response, err)
		}
		_ = response.Body.Close()
		if status != http.StatusSwitchingProtocols {
			if conn != nil {
				_ = conn.Close()
				t.Fatal("voice handshake succeeded for an unauthorized request")
			}
			return nil
		}
		if err != nil || conn.Subprotocol() != voiceProtocol {
			t.Fatalf("voice subprotocol: %v", err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	dial(b, ma, server.URL, http.StatusUnauthorized)
	dial(a, ma, "http://other.example", http.StatusForbidden)
	readJoin := func(conn *websocket.Conn) string {
		t.Helper()
		event := nextVoiceEvent(t, conn)
		if event.Type != "joined" || event.SelfID == "" || len(event.ICEServers) != 1 || !event.AudioStatus {
			t.Fatalf("voice admission message: %+v", event)
		}
		return event.SelfID
	}
	ca := dial(a, ma, server.URL, http.StatusSwitchingProtocols)
	idA := readJoin(ca)
	roomPath := "/api/rooms/" + room.RoomID
	presence := decodeAuthorship[struct{ Participants []participantDTO }](t,
		h.call(t, b, "GET", roomPath, mb.ResumeToken, nil, http.StatusOK))
	if len(presence.Participants) != 2 ||
		!slices.ContainsFunc(presence.Participants, func(p participantDTO) bool {
			return p.ParticipantID == ma.ParticipantID && p.InVoice
		}) || !slices.ContainsFunc(presence.Participants, func(p participantDTO) bool {
		return p.ParticipantID == mb.ParticipantID && !p.InVoice
	}) {
		t.Fatalf("room member should see who is in voice before joining: %+v", presence.Participants)
	}
	h.call(t, guest, "GET", roomPath, other.ResumeToken, nil, http.StatusUnauthorized)

	cb := dial(b, mb, server.URL, http.StatusSwitchingProtocols)
	cOther := dial(guest, other, server.URL, http.StatusSwitchingProtocols)
	idB, idOther := readJoin(cb), readJoin(cOther)
	readRoster := func(conn *websocket.Conn, want int) []rooms.VoiceParticipant {
		t.Helper()
		for {
			event := nextVoiceEvent(t, conn)
			if event.Type != "roster" {
				t.Fatalf("unexpected voice event: %s", event.Type)
			}
			if len(event.Participants) == want {
				return event.Participants
			}
		}
	}
	readRoster(ca, 2)
	readRoster(cb, 2)
	readRoster(cOther, 1)
	send := func(conn *websocket.Conn, message voiceRequest) {
		t.Helper()
		if err := conn.WriteJSON(message); err != nil {
			t.Fatal(err)
		}
	}
	offer := rooms.VoiceSignal{Type: "offer", SDP: "v=0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\n"}
	send(ca, voiceRequest{Type: "signal", To: idB, Signal: &offer})
	if event := nextVoiceEvent(t, cb); event.Type != "signal" || event.From != idA || event.Signal == nil || event.Signal.SDP != offer.SDP {
		t.Fatalf("offer was not routed to its recipient: %+v", event)
	}

	send(ca, voiceRequest{Type: "signal", To: idOther, Signal: &offer})
	enabled := true
	send(ca, voiceRequest{Type: "microphone", MicrophoneOn: &enabled})
	roster := readRoster(cb, 2)
	var microphoneOn bool
	for _, participant := range roster {
		if participant.ParticipantID == ma.ParticipantID && participant.Name == "Ana" {
			microphoneOn = participant.MicrophoneOn
		}
	}
	if !microphoneOn {
		t.Fatal("microphone state was not shared with the same call")
	}
	disabled := false
	send(ca, voiceRequest{Type: "audio", AudioOn: &disabled})
	if !slices.ContainsFunc(readRoster(cb, 2), func(member rooms.VoiceParticipant) bool {
		return member.PeerID == idA && member.MicrophoneOn && member.AudioOn != nil && !*member.AudioOn
	}) {
		t.Fatal("muted audio status was not shared independently of the microphone")
	}

	send(cOther, voiceRequest{Type: "microphone", MicrophoneOn: &enabled})
	// The other room's socket should see only its own new roster.
	if roster := readRoster(cOther, 1); !roster[0].MicrophoneOn || roster[0].AudioOn != nil {
		t.Fatal("other room did not receive its own roster")
	}

	joinGuestVoice := func(name string) *websocket.Conn {
		membership := joinChatRoom(t, h, guest, room.AccessCode, name)
		return dial(guest, membership, server.URL, http.StatusSwitchingProtocols)
	}
	cc, cd := joinGuestVoice("Cris"), joinGuestVoice("Dani")
	readJoin(cc)
	readJoin(cd)
	readRoster(cb, rooms.MaxVoiceParticipants)
	expectVoiceClose(t, joinGuestVoice("Eli"), voiceCallFull)
	if err := cd.Close(); err != nil {
		t.Fatal(err)
	}
	readRoster(cb, 3)
	state := decodeAuthorship[struct{ Participants []participantDTO }](t,
		h.call(t, b, "GET", "/api/rooms/"+room.RoomID, mb.ResumeToken, nil, http.StatusOK))
	if len(state.Participants) != 5 {
		t.Fatalf("leaving voice changed room membership: %+v", state.Participants)
	}
	if !slices.ContainsFunc(state.Participants, func(p participantDTO) bool {
		return p.Name == "Dani" && !p.InVoice
	}) {
		t.Fatal("room presence still shows Dani in the call after her voice socket closed")
	}

	video := rooms.VoiceSignal{Type: "offer", SDP: "v=0\r\nm=video 9 UDP/TLS/RTP/SAVPF 96\r\n"}
	send(cc, voiceRequest{Type: "signal", To: idB, Signal: &video})
	expectVoiceClose(t, cc, websocket.ClosePolicyViolation)
	readRoster(cb, 2)
	h.call(t, a, "POST", "/api/auth/logout", "", nil, http.StatusNoContent)
	expectVoiceClose(t, ca, voiceAccessEnded)
	readRoster(cb, 1)
}

func TestVoiceTURNCredentialsExpireAndKeepSharedSecretOnServer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "turn-secret")
	if err := os.WriteFile(path, []byte("0123456789abcdef0123456789abcdef\n"), 0600); err != nil {
		t.Fatal(err)
	}
	const relay = "turns:relay.example.test:443?transport=tcp"
	config, err := LoadVoiceICE(relay, path)
	if err != nil {
		t.Fatal(err)
	}
	servers := config.servers("peer", time.Unix(1700000000, 0))
	if len(servers) != 2 {
		t.Fatalf("want STUN and TURN: got %d servers", len(servers))
	}
	if got := servers[1]; len(got.URLs) != 1 || got.URLs[0] != relay ||
		got.Username != "1700014400:peer" || got.Credential != "Vj8/RTZXpdGIEJrJcxob9RlZd/o=" {
		t.Fatal("unexpected TURN REST credential")
	}
	if _, err := LoadVoiceICE(relay, ""); err == nil {
		t.Fatal("accepted relay configuration without the secret")
	}
}
