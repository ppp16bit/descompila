package httpapi

import (
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
	ysync "github.com/reearth/ygo/sync"
)

func dialAccountRoom(t *testing.T, h *authorshipAPI, client *http.Client, roomID, token string, clientID uint64, want int) *websocket.Conn {
	t.Helper()
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second, Jar: client.Jar,
		Subprotocols: []string{"caminho-room-v1", "resume." + token, "client." + strconv.FormatUint(clientID, 10)}}
	uri := "ws" + strings.TrimPrefix(h.server.URL, "http") + "/api/rooms-sync/" + roomID
	conn, response, err := dialer.Dial(uri, http.Header{"Origin": []string{h.server.URL}})
	if want != 101 {
		if conn != nil {
			conn.Close()
			t.Fatal("rejected account upgraded")
		}
		if response == nil {
			t.Fatal("no HTTP response", err)
		}
		response.Body.Close()
		if err == nil || response.StatusCode != want {
			t.Fatal("unexpected handshake result", response.StatusCode, err)
		}
		return nil
	}
	if err != nil {
		t.Fatal("account socket failed", err)
	}
	t.Cleanup(func() { conn.Close() })
	if conn.Subprotocol() != "caminho-room-v1" {
		t.Fatal("credential echoed as subprotocol")
	}
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for i := 0; i < 2; i++ {
		if _, _, err := conn.ReadMessage(); err != nil {
			t.Fatal("initial sync failed", err)
		}
	}
	return conn
}

func socketSourceUpdate(doc *crdt.Doc) []byte {
	message := encoding.NewEncoder()
	message.WriteVarUint(0)
	message.WriteRaw(ysync.EncodeUpdate(doc.EncodeStateAsUpdate()))
	return message.Bytes()
}

func assertSocketSource(t *testing.T, conn *websocket.Conn, want string) {
	t.Helper()
	local := crdt.New()
	defer local.Destroy()
	text := local.GetText("source")
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for text.ToString() != want {
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatal("remote code was not delivered", err)
		}
		decoder := encoding.NewDecoder(data)
		tag, err := decoder.ReadVarUint()
		if err != nil {
			t.Fatal(err)
		}
		if tag != 0 {
			continue
		}
		kind, update, err := ysync.ReadSyncMessage(decoder.RemainingBytes())
		if err != nil {
			t.Fatal(err)
		}
		if kind == ysync.MsgSyncStep1 {
			continue
		}
		if err := crdt.ApplyUpdateV1(local, update, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func assertSessionSocketClosed(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(4 * time.Second))
	for {
		_, _, err := conn.ReadMessage()
		if err == nil {
			continue
		}
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			t.Fatal("socket stayed open after session invalidation")
		}
		if !websocket.IsCloseError(err, 4001, websocket.CloseAbnormalClosure) {
			t.Fatal("unexpected close", err)
		}
		return
	}
}

func assertRoomSocketAlive(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte{3}); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatal("another participant's socket was closed", err)
		}
		tag, err := encoding.NewDecoder(data).ReadVarUint()
		if err != nil {
			t.Fatal(err)
		}
		if tag == 1 {
			return
		}
	}
}

func TestAccountRoomWebSocketSharedExecutionRevocationAndReconnect(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "sockets.db"))
	ana, a := h.account(t, "Ana", identity.RoleStudent)
	_, b := h.account(t, "Bia", identity.RoleTeacher)
	guest := &http.Client{Timeout: 10 * time.Second}
	room := decodeAuthorship[roomIdentityDTO](t, h.call(t, guest, "POST", "/api/rooms", "", nil, 201))
	join := func(client *http.Client, name string) membershipDTO {
		return decodeAuthorship[membershipDTO](t, h.call(t, client, "POST", "/api/rooms/join", "", map[string]string{"accessCode": room.AccessCode, "name": name}, 200))
	}
	ma, mb, mg := join(a, "fake"), join(b, "fake"), join(guest, "Ana")
	ca := dialAccountRoom(t, h, a, room.RoomID, ma.ResumeToken, 101, 101)
	cb := dialAccountRoom(t, h, b, room.RoomID, mb.ResumeToken, 202, 101)
	cg := dialAccountRoom(t, h, guest, room.RoomID, mg.ResumeToken, 303, 101)
	dialAccountRoom(t, h, b, room.RoomID, ma.ResumeToken, 404, 401)
	source := "var n: numero\nleia n\nescreva \"Dobro: ${n * 2}\"\n"
	local := crdt.New()
	defer local.Destroy()
	text := local.GetText("source")
	local.Transact(func(tx *crdt.Transaction) { text.Insert(tx, 0, source, nil) })
	if err := ca.WriteMessage(websocket.BinaryMessage, socketSourceUpdate(local)); err != nil {
		t.Fatal(err)
	}
	assertSocketSource(t, cb, source)
	base := "/api/rooms/" + room.RoomID
	inputs := decodeAuthorship[roomInputsDTO](t, h.call(t, a, "PUT", base+"/inputs", ma.ResumeToken, map[string]any{"revision": 0, "inputs": []string{"5"}}, 200))
	other := decodeAuthorship[roomInputsDTO](t, h.call(t, b, "GET", base+"/inputs", mb.ResumeToken, nil, 200))
	if inputs.Revision != other.Revision || len(other.Inputs) != 1 || other.Inputs[0] != "5" {
		t.Fatal(inputs, other)
	}
	status := decodeAuthorship[roomExecutionStatusDTO](t, h.call(t, a, "POST", base+"/executions", ma.ResumeToken, map[string]any{"expectedSource": source, "inputsRevision": inputs.Revision}, 202))
	var result roomExecutionDTO
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		result = decodeAuthorship[roomExecutionDTO](t, h.call(t, b, "GET", base+"/executions/"+status.ID, mb.ResumeToken, nil, 200))
		if result.Result != nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if result.Result == nil || result.Result.Output != "Dobro: 10\n" || result.Status.UserID == nil || *result.Status.UserID != ana.ID || result.Snapshot.Source != source {
		t.Fatal(result)
	}
	common := decodeAuthorship[roomExecutionDTO](t, h.call(t, guest, "GET", base+"/executions/"+status.ID, mg.ResumeToken, nil, 200))
	if common.Result == nil || common.Result.Output != result.Result.Output || common.Status.ID != status.ID {
		t.Fatal("participants did not receive common result", common)
	}
	h.call(t, a, "POST", "/api/auth/logout", "", nil, 204)
	// An update after the logout acknowledgement must not enter the document.
	local.Transact(func(tx *crdt.Transaction) { text.Insert(tx, 0, "# rejected\n", nil) })
	_ = ca.WriteMessage(websocket.BinaryMessage, socketSourceUpdate(local))
	assertSessionSocketClosed(t, ca)
	state := decodeAuthorship[roomWorkspaceDTO](t, h.call(t, b, "GET", base+"/workspace", mb.ResumeToken, nil, 200)).Room
	if len(state.Participants) != 2 {
		t.Fatal("logout retained participation", state)
	}
	// Execution admission compares against the actual Go document.
	h.call(t, b, "POST", base+"/executions", mb.ResumeToken, map[string]any{"expectedSource": source, "inputsRevision": inputs.Revision}, 202)
	assertRoomSocketAlive(t, cb)
	assertRoomSocketAlive(t, cg)
	dialAccountRoom(t, h, a, room.RoomID, ma.ResumeToken, 101, 401)
	h.login(t, a, "Ana")
	dialAccountRoom(t, h, a, room.RoomID, ma.ResumeToken, 101, 401)
	rejoined := joinChatRoom(t, h, a, room.AccessCode, "Ana")
	connection := dialAccountRoom(t, h, a, room.RoomID, rejoined.ResumeToken, 105, 101)
	replacement := joinChatRoom(t, h, a, room.AccessCode, "Ana")
	assertSessionSocketClosed(t, connection)
	h.call(t, a, "GET", base+"/workspace", rejoined.ResumeToken, nil, 401)
	reconnected := dialAccountRoom(t, h, a, room.RoomID, replacement.ResumeToken, 106, 101)
	state = decodeAuthorship[roomWorkspaceDTO](t, h.call(t, b, "GET", base+"/workspace", mb.ResumeToken, nil, 200)).Room
	if len(state.Participants) != 3 {
		t.Fatal("rejoining duplicated a participation", state.Participants)
	}
	h.call(t, a, "GET", base+"/workspace", replacement.ResumeToken, nil, 200)
	// An idle socket also closes when the database session expires.
	if _, err := h.db.SQL().Exec("UPDATE user_sessions SET created_at=1,expires_at=2 WHERE user_id=?", ana.ID); err != nil {
		t.Fatal(err)
	}
	assertSessionSocketClosed(t, reconnected)
	h.call(t, a, "GET", base+"/workspace", replacement.ResumeToken, nil, 401)
	assertRoomSocketAlive(t, cb)
	assertRoomSocketAlive(t, cg)
}
