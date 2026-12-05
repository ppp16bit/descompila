package httpapi

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/reearth/ygo/crdt"
)

func completedOwnedRoom(t *testing.T, h *authorshipAPI, client *http.Client, path, token string) roomExecutionDTO {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		value := decodeAuthorship[roomExecutionDTO](t, h.call(t, client, "GET", path, token, nil, 200))
		if value.Status.State == "finished" {
			return value
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("shared execution did not finish")
	return roomExecutionDTO{}
}

func TestRoomHTTPHistoryLastLeaveAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "room-history.db")
	h := newAuthorshipAPI(t, path)
	owner, a := h.account(t, "Ana", identity.RoleStudent)
	_, b := h.account(t, "Bia", identity.RoleTeacher)
	guest := &http.Client{Timeout: 10 * time.Second}
	for _, body := range []map[string]string{{"title": "linha\nnova"}, {"title": strings.Repeat("á", 101)}, {"ownerUserId": "outra-conta"}, {"role": "professor"}} {
		h.call(t, a, "POST", "/api/rooms", "", body, 400)
	}
	r := decodeAuthorship[roomIdentityDTO](t, h.call(t, a, "POST", "/api/rooms", "", map[string]string{"title": "  Aula de lógica  "}, 201))
	join := func(client *http.Client, name string) membershipDTO {
		return decodeAuthorship[membershipDTO](t, h.call(t, client, "POST", "/api/rooms/join", "", map[string]string{"accessCode": r.AccessCode, "name": name}, 200))
	}
	ma, mb, mg := join(a, "fake"), join(b, "fake"), join(guest, "Convidado")
	ca := dialAccountRoom(t, h, a, r.RoomID, ma.ResumeToken, 1101, 101)
	cb := dialAccountRoom(t, h, b, r.RoomID, mb.ResumeToken, 1102, 101)
	cg := dialAccountRoom(t, h, guest, r.RoomID, mg.ResumeToken, 1103, 101)
	source := "var n: numero\nleia n\nescreva \"Dobro: ${n * 2}\"\n"
	local := crdt.New()
	defer local.Destroy()
	text := local.GetText("source")
	local.Transact(func(tx *crdt.Transaction) { text.Insert(tx, 0, source, nil) })
	if err := ca.WriteMessage(2, socketSourceUpdate(local)); err != nil {
		t.Fatal(err)
	}
	assertSocketSource(t, cb, source)
	base := "/api/rooms/" + r.RoomID
	state := decodeAuthorship[roomWorkspaceDTO](t, h.call(t, b, "GET", base+"/workspace", mb.ResumeToken, nil, 200)).Room
	if state.OwnerUserID == nil || *state.OwnerUserID != owner.ID || state.Title != "Aula de lógica" || state.State != "open" {
		t.Fatal(state)
	}
	h.call(t, a, "PUT", base+"/inputs", ma.ResumeToken, map[string]any{"revision": 0, "inputs": []string{"5"}}, 200)
	start := func(client *http.Client, token string) roomExecutionStatusDTO {
		return decodeAuthorship[roomExecutionStatusDTO](t, h.call(t, client, "POST", base+"/executions", token, map[string]any{"expectedSource": source, "inputsRevision": 1}, 202))
	}
	first := start(a, ma.ResumeToken)
	resultPath := base + "/executions/" + first.ID
	result := completedOwnedRoom(t, h, b, resultPath, mb.ResumeToken)
	if result.Result == nil || result.Result.Output != "Dobro: 10\n" || result.Status.UserID == nil || *result.Status.UserID != owner.ID || result.Snapshot.Source != source {
		t.Fatal(result)
	}
	workspacePath := base + "/workspace"
	h.call(t, guest, "GET", workspacePath, "", nil, http.StatusUnauthorized)
	h.call(t, guest, "GET", workspacePath, mb.ResumeToken, nil, http.StatusUnauthorized)
	h.call(t, a, "GET", workspacePath, mb.ResumeToken, nil, http.StatusUnauthorized)
	workspace := decodeAuthorship[struct {
		Room      json.RawMessage         `json:"room"`
		Inputs    roomInputsDTO           `json:"inputs"`
		Execution *roomExecutionStatusDTO `json:"execution"`
	}](t, h.call(t, guest, "GET", workspacePath, mg.ResumeToken, nil, http.StatusOK))
	fields := decodeAuthorship[map[string]json.RawMessage](t, workspace.Room)
	summary := decodeAuthorship[roomStateDTO](t, workspace.Room)
	if _, ok := fields["source"]; ok || summary.RoomID != r.RoomID || summary.State != "open" || len(summary.Participants) != 3 {
		t.Fatalf("unexpected workspace room state: %s", workspace.Room)
	}
	if workspace.Inputs.Revision != 1 || !reflect.DeepEqual(workspace.Inputs.Inputs, []string{"5"}) ||
		workspace.Execution == nil || !reflect.DeepEqual(*workspace.Execution, result.Status) {
		t.Fatalf("workspace did not return inputs and current execution: %+v", workspace)
	}

	second := start(guest, mg.ResumeToken)
	completedOwnedRoom(t, h, a, base+"/executions/"+second.ID, ma.ResumeToken)
	old := decodeAuthorship[roomExecutionDTO](t, h.call(t, guest, "GET", resultPath, mg.ResumeToken, nil, 200))
	if !reflect.DeepEqual(old, result) {
		t.Fatal("previous execution was replaced", old, result)
	}
	page := decodeAuthorship[struct {
		Items  []roomExecutionStatusDTO `json:"items"`
		Limit  int                      `json:"limit"`
		Offset int                      `json:"offset"`
	}](t, h.call(t, b, "GET", base+"/history?limit=1&offset=1", mb.ResumeToken, nil, 200))
	if len(page.Items) != 1 || page.Items[0].ID != first.ID || page.Limit != 1 || page.Offset != 1 {
		t.Fatal(page)
	}
	h.call(t, b, "GET", base+"/history", "", nil, 404)
	h.call(t, b, "GET", resultPath, "", nil, 404)
	h.call(t, a, "GET", resultPath, "wrong", nil, 401)
	h.call(t, guest, "GET", base+"/history", "", nil, 401)
	h.call(t, b, "POST", base+"/close", mb.ResumeToken, nil, 404)
	h.call(t, guest, "POST", base+"/close", mg.ResumeToken, nil, 401)
	h.call(t, a, "POST", base+"/close", "", map[string]any{}, 400)
	h.call(t, a, "POST", base+"/close", "", nil, 403, map[string]string{"Origin": "https://other.test"})
	// Ownership survives leaving one's participation. Closure is a separate action.
	h.call(t, a, "POST", base+"/leave", ma.ResumeToken, nil, 204)
	assertSessionSocketClosed(t, ca)
	assertRoomSocketAlive(t, cb)
	closed := decodeAuthorship[roomRecordDTO](t, h.call(t, a, "POST", base+"/close", "", nil, 200))
	if closed.State != "closed" || closed.Reason != "owner_closed" || closed.ClosedAt == nil {
		t.Fatal(closed)
	}
	assertSessionSocketClosed(t, cb)
	assertSessionSocketClosed(t, cg)
	again := decodeAuthorship[roomRecordDTO](t, h.call(t, a, "POST", base+"/close", "", nil, 200))
	if !reflect.DeepEqual(closed, again) {
		t.Fatal("close not idempotent")
	}
	h.call(t, b, "POST", base+"/executions", mb.ResumeToken, map[string]any{"expectedSource": source, "inputsRevision": 1}, 410)
	h.call(t, b, "PUT", base+"/inputs", mb.ResumeToken, map[string]any{"revision": 1, "inputs": []string{}}, 410)
	h.call(t, b, "POST", "/api/rooms/join", "", map[string]string{"accessCode": r.AccessCode}, 410)
	dialAccountRoom(t, h, b, r.RoomID, mb.ResumeToken, 1104, 410)
	// A closed document still has a readable terminal result during token TTL.
	read := decodeAuthorship[roomExecutionDTO](t, h.call(t, b, "GET", resultPath, mb.ResumeToken, nil, 200))
	if !reflect.DeepEqual(result, read) {
		t.Fatal(read)
	}
	h.call(t, a, "GET", base+"/history?limit=0", "", nil, 400)
	h.call(t, a, "GET", base+"/history?offset=-1", "", nil, 400)
	h.call(t, a, "GET", "/api/rooms/owned", "", nil, 404)
	h.call(t, a, "DELETE", base+"/history", "", nil, 405)

	h.call(t, b, "POST", base+"/leave", mb.ResumeToken, nil, 204)
	h.call(t, a, "GET", resultPath, "", nil, 200)
	h.call(t, guest, "POST", base+"/leave", mg.ResumeToken, nil, 204)
	h.call(t, a, "GET", resultPath, "", nil, 404)
	h.call(t, b, "GET", base+"/workspace", mb.ResumeToken, nil, 404)
	h.call(t, b, "POST", "/api/rooms/join", "", map[string]string{"accessCode": r.AccessCode}, 404)

	h.close(t)
	h = newAuthorshipAPI(t, path)
	h.call(t, a, "GET", resultPath, "", nil, 404)
	h.call(t, a, "POST", "/api/auth/logout", "", nil, 204)
	h.call(t, a, "GET", resultPath, "", nil, 401)
}

func TestRoomHTTPIdentifiesCreatorByAdmission(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "room-creator.db"))
	guest := &http.Client{Timeout: 10 * time.Second}
	type creation struct {
		membershipDTO
		AccessCode string `json:"accessCode"`
	}
	create := func(client *http.Client, name string) creation {
		return decodeAuthorship[creation](t, h.call(t, client, "POST", "/api/rooms", "", map[string]string{"name": name}, 201))
	}
	join := func(client *http.Client, code, name string) membershipDTO {
		return decodeAuthorship[membershipDTO](t, h.call(t, client, "POST", "/api/rooms/join", "", map[string]string{"accessCode": code, "name": name}, 200))
	}
	check := func(observer membershipDTO, creatorID string) {
		t.Helper()
		state := decodeAuthorship[roomWorkspaceDTO](t, h.call(t, guest, "GET", "/api/rooms/"+observer.RoomID+"/workspace", observer.ResumeToken, nil, 200)).Room
		if len(state.Participants) != 2 {
			t.Fatalf("want 2 participants, got %d", len(state.Participants))
		}
		for _, person := range state.Participants {
			if person.IsCreator != (person.ParticipantID == creatorID) {
				t.Fatalf("unexpected creator classification for participant %s", person.ParticipantID)
			}
		}
	}
	h.call(t, guest, "POST", "/api/rooms", "", map[string]string{"name": "   "}, 400)
	h.call(t, guest, "POST", "/api/rooms", "", map[string]string{"name": "Ana", "title": "Sala"}, 401)
	anonymous := create(guest, "Ana")
	if anonymous.Name != "Ana" || anonymous.UserID != nil || anonymous.ResumeToken == "" || anonymous.ParticipantID == "" {
		t.Fatal("guest creation did not return a guest membership")
	}
	// Matching names have no effect on creator identity.
	observer := join(guest, anonymous.AccessCode, "Ana")
	check(observer, anonymous.ParticipantID)
	h.call(t, guest, "POST", "/api/rooms/"+anonymous.RoomID+"/close", anonymous.ResumeToken, nil, 401)

	owner, account := h.account(t, "Bia", identity.RoleStudent)
	owned := create(account, "Nome ignorado")
	if owned.Name != "Bia" || owned.UserID == nil || *owned.UserID != owner.ID {
		t.Fatal("account creation did not use the authenticated identity")
	}
	observer = join(guest, owned.AccessCode, "Bia")
	check(observer, owned.ParticipantID)
	rejoined := join(account, owned.AccessCode, "Nome ignorado")
	if rejoined.ParticipantID == owned.ParticipantID {
		t.Fatal("the room did not renew account membership")
	}
	check(observer, rejoined.ParticipantID)
}
