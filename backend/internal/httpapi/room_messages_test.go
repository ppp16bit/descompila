package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/identity"
)

type chatHTTPMessage struct {
	ID              string    `json:"id"`
	RoomID          string    `json:"roomId"`
	Sequence        uint64    `json:"sequence"`
	ParticipantID   string    `json:"participantId"`
	ParticipantName string    `json:"participantName"`
	UserID          *string   `json:"userId"`
	ClientMessageID string    `json:"clientMessageId"`
	Text            string    `json:"text"`
	CreatedAt       time.Time `json:"createdAt"`
}

type chatHTTPAck struct {
	Message   chatHTTPMessage `json:"message"`
	Duplicate bool            `json:"duplicate"`
}

type chatHTTPPage struct {
	Items     []chatHTTPMessage `json:"items"`
	NextAfter uint64            `json:"nextAfter"`
	HasMore   bool              `json:"hasMore"`
}

func joinChatRoom(t *testing.T, h *authorshipAPI, client *http.Client, code, name string) membershipDTO {
	t.Helper()
	return decodeAuthorship[membershipDTO](t, h.call(t, client, "POST", "/api/rooms/join", "", map[string]string{"accessCode": code, "name": name}, 200))
}

func sendChatMessage(t *testing.T, h *authorshipAPI, client *http.Client, path, token, clientID, text string, status int) chatHTTPAck {
	t.Helper()
	return decodeAuthorship[chatHTTPAck](t, h.call(t, client, "POST", path, token, map[string]string{"clientMessageId": clientID, "text": text}, status))
}

func TestRoomMessagesHTTPIdentityOrderingDeduplicationAndHistory(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "chat.db")
	h := newAuthorshipAPI(t, databasePath)
	ana, a := h.account(t, "Ana", identity.RoleStudent)
	bia, b := h.account(t, "Bia", identity.RoleTeacher)
	guest := &http.Client{Timeout: 10 * time.Second}
	r := decodeAuthorship[roomIdentityDTO](t, h.call(t, a, "POST", "/api/rooms", "", nil, 201))
	ma, mb, mg := joinChatRoom(t, h, a, r.AccessCode, "Bia"), joinChatRoom(t, h, b, r.AccessCode, "Ana"), joinChatRoom(t, h, guest, r.AccessCode, "Ana")
	path := "/api/rooms/" + r.RoomID + "/messages"
	empty := decodeAuthorship[chatHTTPPage](t, h.call(t, a, "GET", path, ma.ResumeToken, nil, 200))
	if empty.Items == nil || len(empty.Items) != 0 || empty.HasMore || empty.NextAfter != 0 {
		t.Fatal("empty chat is not an empty canonical page", empty)
	}
	text := "  Olá, turma!\n\tVamos observar <condições>.  "
	first := sendChatMessage(t, h, a, path, ma.ResumeToken, "message-client-01", text, 201)
	if first.Duplicate || first.Message.ID == "" || first.Message.ID == first.Message.ClientMessageID || first.Message.Sequence != 1 || first.Message.RoomID != r.RoomID || first.Message.ParticipantID != ma.ParticipantID || first.Message.ParticipantName != "Ana" || first.Message.UserID == nil || *first.Message.UserID != ana.ID || first.Message.Text != text || first.Message.CreatedAt.IsZero() || first.Message.CreatedAt.Location() != time.UTC {
		t.Fatal("message identity or text was not canonical", first)
	}
	retry := sendChatMessage(t, h, a, path, ma.ResumeToken, "message-client-01", text, 200)
	if !retry.Duplicate || !reflect.DeepEqual(first.Message, retry.Message) {
		t.Fatal("retry created another message or changed its identity", first, retry)
	}
	h.call(t, a, "POST", path, ma.ResumeToken, map[string]string{"clientMessageId": "message-client-01", "text": "Different payload"}, 409)
	// Client IDs are scoped to the participation, not display name or room alone.
	second := sendChatMessage(t, h, b, path, mb.ResumeToken, "message-client-01", "Entendi.", 201)
	third := sendChatMessage(t, h, guest, path, mg.ResumeToken, "message-client-01", "Também estou aqui.", 201)
	if second.Message.Sequence != 2 || second.Message.ParticipantName != "Bia" || second.Message.UserID == nil || *second.Message.UserID != bia.ID || third.Message.Sequence != 3 || third.Message.ParticipantID != mg.ParticipantID || third.Message.ParticipantName != "Ana" || third.Message.UserID != nil {
		t.Fatal("guest adopted an account or sequence was not room-wide", second, third)
	}
	page := decodeAuthorship[chatHTTPPage](t, h.call(t, b, "GET", path+"?after=0&limit=2", mb.ResumeToken, nil, 200))
	if len(page.Items) != 2 || page.Items[0].ID != first.Message.ID || page.Items[1].ID != second.Message.ID || page.NextAfter != 2 || !page.HasMore {
		t.Fatal("message pagination is not ordered by exclusive cursor", page)
	}
	last := decodeAuthorship[chatHTTPPage](t, h.call(t, guest, "GET", path+"?after=2&limit=2", mg.ResumeToken, nil, 200))
	if len(last.Items) != 1 || !reflect.DeepEqual(last.Items[0], third.Message) || last.NextAfter != 3 || last.HasMore {
		t.Fatal(last)
	}
	after := decodeAuthorship[chatHTTPPage](t, h.call(t, a, "GET", path+"?after=3", ma.ResumeToken, nil, 200))
	if after.Items == nil || len(after.Items) != 0 || after.NextAfter != 3 || after.HasMore {
		t.Fatal("empty page lost reconnection cursor", after)
	}
	h.call(t, b, "GET", path, ma.ResumeToken, nil, 401)
	h.call(t, guest, "POST", path, ma.ResumeToken, map[string]string{"clientMessageId": "message-client-04", "text": "Fake Ana"}, 401)
	h.call(t, b, "GET", path, "", nil, 404)
	h.call(t, a, "GET", path, "invalid-token", nil, 401)
	h.call(t, guest, "GET", path, "", nil, 401)
	other := decodeAuthorship[roomIdentityDTO](t, h.call(t, b, "POST", "/api/rooms", "", nil, 201))
	otherMember := joinChatRoom(t, h, b, other.AccessCode, "Bia")
	otherPath := "/api/rooms/" + other.RoomID + "/messages"
	h.call(t, a, "GET", otherPath, ma.ResumeToken, nil, 401)
	otherPage := decodeAuthorship[chatHTTPPage](t, h.call(t, b, "GET", otherPath, otherMember.ResumeToken, nil, 200))
	if len(otherPage.Items) != 0 || otherPage.NextAfter != 0 {
		t.Fatal("messages leaked into another room", otherPage)
	}
	h.call(t, b, "GET", otherPath+"?after=1", otherMember.ResumeToken, nil, 400)
	h.call(t, a, "POST", "/api/rooms/"+r.RoomID+"/close", "", nil, 200)
	h.call(t, a, "POST", path, ma.ResumeToken, map[string]string{"clientMessageId": "message-client-01", "text": text}, 410)
	closedPage := decodeAuthorship[chatHTTPPage](t, h.call(t, b, "GET", path, mb.ResumeToken, nil, 200))
	if len(closedPage.Items) != 3 || closedPage.NextAfter != 3 {
		t.Fatal("closure lost messages", closedPage)
	}
	h.close(t)
	h = newAuthorshipAPI(t, databasePath)
	restored := decodeAuthorship[chatHTTPPage](t, h.call(t, a, "GET", path, "", nil, 200))
	if !reflect.DeepEqual(restored, closedPage) {
		t.Fatal("messages or authorship changed on reopen", restored, closedPage)
	}
	h.call(t, b, "GET", path, "", nil, 404)
	h.call(t, b, "GET", path, mb.ResumeToken, nil, 404)
	h.call(t, a, "GET", path, ma.ResumeToken, nil, 404)
}

func TestRoomMessagesHTTPValidationAndNoIdentitySpoofing(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "chat-validation.db"))
	guest := &http.Client{Timeout: 10 * time.Second}
	r := decodeAuthorship[roomIdentityDTO](t, h.call(t, guest, "POST", "/api/rooms", "", nil, 201))
	p := joinChatRoom(t, h, guest, r.AccessCode, "Participante")
	path := "/api/rooms/" + r.RoomID + "/messages"
	for _, body := range []map[string]any{
		{}, {"clientMessageId": "message-client-01"}, {"text": "Mensagem"},
		{"clientMessageId": "short", "text": "Mensagem"},
		{"clientMessageId": "message-client-01", "text": " \n\t "},
		{"clientMessageId": "message-client-01", "text": "Não\x00aceito"},
		{"clientMessageId": "message-client-01", "text": strings.Repeat("á", 4001)},
		{"clientMessageId": strings.Repeat("a", 65), "text": "Mensagem"},
		{"clientMessageId": "message-client-çç", "text": "Mensagem"},
		{"clientMessageId": "message-client-01", "text": nil},
		{"clientMessageId": "message-client-01", "text": "Mensagem", "participantName": "Professor"},
		{"clientMessageId": "message-client-01", "text": "Mensagem", "userId": "other"},
		{"clientMessageId": "message-client-01", "text": "Mensagem", "role": "professor"},
		{"clientMessageId": "message-client-01", "text": "Mensagem", "sequence": 12},
		{"clientMessageId": "message-client-01", "text": "Mensagem", "createdAt": "2020-01-01T00:00:00Z"},
	} {
		h.call(t, guest, "POST", path, p.ResumeToken, body, 400)
	}
	for _, query := range []string{
		"?after=-1", "?after=1", "?after=18446744073709551616", "?after=no",
		"?limit=0", "?limit=101", "?limit=no", "?wait=-1", "?wait=21", "?wait=0.5",
		"?after=0&after=0", "?limit=20&limit=20", "?wait=0&wait=0", "?unknown=1",
	} {
		h.call(t, guest, "GET", path+query, p.ResumeToken, nil, 400)
	}
	for _, query := range []string{"after=%zz", "after=0;limit=1", "after=0&%zz=1"} {
		request := httptest.NewRequest("GET", h.server.URL+path, nil)
		request.URL.RawQuery = query
		request.Header.Set("Authorization", "Bearer "+p.ResumeToken)
		request.Header.Set("Origin", h.server.URL)
		recorder := httptest.NewRecorder()
		h.server.Config.Handler.ServeHTTP(recorder, request)
		if recorder.Code != 400 {
			t.Fatal("malformed query silently fell back to another cursor", query, recorder.Code, recorder.Body.String())
		}
	}
	h.call(t, guest, "DELETE", path, p.ResumeToken, nil, 405)
	maximum := strings.Repeat("😀", 4000)
	accepted := sendChatMessage(t, h, guest, path, p.ResumeToken, "message-client-01", maximum, 201)
	if accepted.Message.Sequence != 1 || accepted.Message.Text != maximum {
		t.Fatal("invalid requests created messages or valid Unicode was changed", accepted)
	}
	read := h.call(t, guest, "GET", path, p.ResumeToken, nil, 200)
	for _, secret := range []string{p.ResumeToken, `"role"`, `"password"`, `"token"`} {
		if strings.Contains(string(read), secret) {
			t.Fatal("credentials or invented authority in message representation", string(read))
		}
	}
}

type chatPendingResponse struct {
	Status int
	Body   []byte
	Err    error
}

func pendingChatHTTP(t *testing.T, h *authorshipAPI, client *http.Client, path, token string) (<-chan chatPendingResponse, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	r, err := http.NewRequestWithContext(ctx, "GET", h.server.URL+path, nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Origin", h.server.URL)
	done := make(chan chatPendingResponse, 1)
	go func() {
		response, err := client.Do(r)
		if err != nil {
			done <- chatPendingResponse{Err: err}
			return
		}
		data, err := io.ReadAll(response.Body)
		response.Body.Close()
		done <- chatPendingResponse{Status: response.StatusCode, Body: data, Err: err}
	}()
	t.Cleanup(cancel)
	return done, cancel
}

func assertChatPending(t *testing.T, done <-chan chatPendingResponse) {
	t.Helper()
	select {
	case response := <-done:
		t.Fatal("empty long polling returned before an event", response.Status, string(response.Body), response.Err)
	case <-time.After(75 * time.Millisecond):
	}
}

func receiveChatPending(t *testing.T, done <-chan chatPendingResponse, want int) []byte {
	t.Helper()
	select {
	case response := <-done:
		if response.Err != nil || response.Status != want {
			t.Fatal("long polling returned unexpected result", response.Status, string(response.Body), response.Err)
		}
		return response.Body
	case <-time.After(4 * time.Second):
		t.Fatal("long polling did not finish after room/message/access changed")
		return nil
	}
}

func TestRoomMessagesHTTPLongPollingDeliversCursorAndClosesWithRoom(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "chat-poll.db"))
	_, a := h.account(t, "Responsável", identity.RoleStudent)
	guest := &http.Client{Timeout: 10 * time.Second}
	r := decodeAuthorship[roomIdentityDTO](t, h.call(t, a, "POST", "/api/rooms", "", nil, 201))
	ma, mg := joinChatRoom(t, h, a, r.AccessCode, "Responsável"), joinChatRoom(t, h, guest, r.AccessCode, "Convidado")
	path := "/api/rooms/" + r.RoomID + "/messages"
	done, cancel := pendingChatHTTP(t, h, guest, path+"?after=0&wait=20", mg.ResumeToken)
	defer cancel()
	assertChatPending(t, done)
	sent := sendChatMessage(t, h, a, path, ma.ResumeToken, "message-client-01", "Vamos começar.", 201)
	page := decodeAuthorship[chatHTTPPage](t, receiveChatPending(t, done, 200))
	if len(page.Items) != 1 || page.Items[0].ID != sent.Message.ID || page.NextAfter != sent.Message.Sequence {
		t.Fatal("long polling failed to resume from cursor", page, sent)
	}
	done, cancel = pendingChatHTTP(t, h, guest, path+"?after=1&wait=20", mg.ResumeToken)
	defer cancel()
	assertChatPending(t, done)
	h.call(t, a, "POST", "/api/rooms/"+r.RoomID+"/close", "", nil, 200)
	receiveChatPending(t, done, 410)
	h.call(t, a, "GET", path+"?after=1&wait=20", "", nil, 400)
}

func TestRoomMessagesHTTPCancelledRequestStopsWaiting(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "chat-cancel.db"))
	guest := &http.Client{Timeout: 10 * time.Second}
	r := decodeAuthorship[roomIdentityDTO](t, h.call(t, guest, "POST", "/api/rooms", "", nil, 201))
	p := joinChatRoom(t, h, guest, r.AccessCode, "Convidado")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	request := httptest.NewRequest("GET", h.server.URL+"/api/rooms/"+r.RoomID+"/messages?wait=20", nil).WithContext(ctx)
	request.Header.Set("Authorization", "Bearer "+p.ResumeToken)
	request.Header.Set("Origin", h.server.URL)
	recorder := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		h.server.Config.Handler.ServeHTTP(recorder, request)
	}()
	select {
	case <-finished:
		t.Fatal("empty long polling did not wait")
	case <-time.After(75 * time.Millisecond):
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("cancelled request retained its polling handler")
	}
	page := decodeAuthorship[chatHTTPPage](t, h.call(t, guest, "GET", "/api/rooms/"+r.RoomID+"/messages", p.ResumeToken, nil, 200))
	if len(page.Items) != 0 || page.NextAfter != 0 {
		t.Fatal("cancellation created or advanced messages", page)
	}
}

func TestRoomMessagesHTTPLongPollingQuotaReleasedOnCancellation(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "chat-wait-quota.db"))
	guest := &http.Client{Timeout: 10 * time.Second}
	r := decodeAuthorship[roomIdentityDTO](t, h.call(t, guest, "POST", "/api/rooms", "", nil, 201))
	p := joinChatRoom(t, h, guest, r.AccessCode, "Convidado")
	path := "/api/rooms/" + r.RoomID + "/messages?wait=20"
	start := func() (<-chan struct{}, context.CancelFunc) {
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)
		request := httptest.NewRequest("GET", h.server.URL+path, nil).WithContext(ctx)
		request.Header.Set("Authorization", "Bearer "+p.ResumeToken)
		request.Header.Set("Origin", h.server.URL)
		finished := make(chan struct{})
		go func() {
			defer close(finished)
			h.server.Config.Handler.ServeHTTP(httptest.NewRecorder(), request)
		}()
		select {
		case <-finished:
			t.Fatal("available long-poll slot rejected before cancellation")
		case <-time.After(75 * time.Millisecond):
		}
		return finished, cancel
	}
	finish := func(done <-chan struct{}, cancel context.CancelFunc) {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("cancelled long-poll slot did not release")
		}
	}
	one, cancelOne := start()
	two, cancelTwo := start()
	rejected := decodeAuthorship[apiError](t, h.call(t, guest, "GET", path, p.ResumeToken, nil, 429))
	if rejected.Code != "message_wait_limit_exceeded" {
		t.Fatal("unexpected quota error", rejected)
	}
	finish(one, cancelOne)
	three, cancelThree := start()
	finish(two, cancelTwo)
	finish(three, cancelThree)
}

func TestRoomMessagesHTTPLongPollingTimeoutAndServerStop(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "chat-stop.db"))
	guest := &http.Client{Timeout: 10 * time.Second}
	r := decodeAuthorship[roomIdentityDTO](t, h.call(t, guest, "POST", "/api/rooms", "", nil, 201))
	p := joinChatRoom(t, h, guest, r.AccessCode, "Convidado")
	path := "/api/rooms/" + r.RoomID + "/messages"
	done, cancel := pendingChatHTTP(t, h, guest, path+"?wait=1", p.ResumeToken)
	defer cancel()
	assertChatPending(t, done)
	page := decodeAuthorship[chatHTTPPage](t, receiveChatPending(t, done, 200))
	if page.Items == nil || len(page.Items) != 0 || page.NextAfter != 0 || page.HasMore {
		t.Fatal("poll timeout invented messages or changed cursor", page)
	}
	done, cancel = pendingChatHTTP(t, h, guest, path+"?wait=20", p.ResumeToken)
	defer cancel()
	assertChatPending(t, done)
	h.rooms.Stop()
	receiveChatPending(t, done, 503)
}

func TestRoomMessagesHTTPLongPollingRevalidatesSession(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "chat-access.db"))
	_, a := h.account(t, "Responsável", identity.RoleStudent)
	_, b := h.account(t, "Aluno", identity.RoleTeacher)
	r := decodeAuthorship[roomIdentityDTO](t, h.call(t, a, "POST", "/api/rooms", "", nil, 201))
	mb := joinChatRoom(t, h, b, r.AccessCode, "Falso")
	path := "/api/rooms/" + r.RoomID + "/messages"
	done, cancel := pendingChatHTTP(t, h, b, path+"?wait=20", mb.ResumeToken)
	defer cancel()
	assertChatPending(t, done)
	h.call(t, b, "POST", "/api/auth/logout", "", nil, 204)
	receiveChatPending(t, done, 401)
	h.login(t, b, "Aluno")
	h.call(t, b, "GET", path, mb.ResumeToken, nil, 200)
	h.call(t, a, "GET", path, "", nil, 200)
}
