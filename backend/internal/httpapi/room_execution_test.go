package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/database"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/rooms"
	caminho "github.com/ppp16bit/descompila/caminho"
	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
	ysync "github.com/reearth/ygo/sync"
)

func roomHTTP(t *testing.T, svc *execution.Service) (*rooms.Manager, *http.ServeMux, rooms.Identity, rooms.Membership, rooms.Membership) {
	t.Helper()
	m := rooms.NewManager()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := m.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	r, err := m.Create()
	if err != nil {
		t.Fatal(err)
	}
	a, err := m.Join(r.AccessCode, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.Join(r.AccessCode, "Bia")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if svc == nil {
		RegisterRooms(mux, m)
	} else {
		registerRoomExecution(mux, m, svc)
	}
	mux.Handle("/", NewHandler(nil))
	return m, mux, r, a, b
}

func roomCall(handler http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}
func roomBody(value any) string { b, _ := json.Marshal(value); return string(b) }

func roomCode(t *testing.T, m *rooms.Manager, r rooms.Identity, p rooms.Membership, source string) {
	t.Helper()
	c, err := m.Connect(r.RoomID, p.ResumeToken, 123)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Release(c)
	doc := crdt.New()
	defer doc.Destroy()
	text := doc.GetText("source")
	doc.Transact(func(tx *crdt.Transaction) { text.Insert(tx, 0, source, nil) })
	e := encoding.NewEncoder()
	e.WriteVarUint(0)
	e.WriteRaw(ysync.EncodeUpdate(doc.EncodeStateAsUpdate()))
	if err := c.Document.Receive(c.Peer, e.Bytes()); err != nil {
		t.Fatal(err)
	}
}

func completedRoomHTTP(t *testing.T, h http.Handler, path, token string) roomExecutionDTO {
	t.Helper()
	end := time.Now().Add(3 * time.Second)
	for time.Now().Before(end) {
		w := roomCall(h, "GET", path, token, "")
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var v roomExecutionDTO
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		if v.Result != nil {
			return v
		}
		runtime.Gosched()
	}
	t.Fatal("execution result timeout")
	return roomExecutionDTO{}
}

func TestRoomReadReplyStartsExactlyOneRun(t *testing.T) {
	manager, handler, room, ana, bia := roomHTTP(t, nil)
	source := "var nome: texto\nleia nome\nescreva nome"
	roomCode(t, manager, room, ana, source)
	base := "/api/rooms/" + room.RoomID
	start := roomCall(handler, "POST", base+"/executions", ana.ResumeToken, roomBody(map[string]any{
		"expectedSource": source, "inputsRevision": 0,
	}))
	if start.Code != http.StatusAccepted {
		t.Fatal(start.Code, start.Body.String())
	}
	path := start.Header().Get("Location")
	before := completedRoomHTTP(t, handler, path, ana.ResumeToken)
	if before.Result.Error == nil || before.Result.Error.Code != "input_exhausted" {
		t.Fatalf("result before reply: %+v", before.Result)
	}

	replies := make(chan *httptest.ResponseRecorder, 2)
	for _, person := range []rooms.Membership{ana, bia} {
		go func() {
			replies <- roomCall(handler, "POST", path+"/continue", person.ResumeToken, roomBody(map[string]string{"value": person.Name}))
		}()
	}
	var accepted, rejected *httptest.ResponseRecorder
	for range 2 {
		response := <-replies
		switch response.Code {
		case http.StatusAccepted:
			accepted = response
		case http.StatusConflict:
			rejected = response
		default:
			t.Fatal(response.Code, response.Body.String())
		}
	}
	if accepted == nil || rejected == nil || !strings.Contains(rejected.Body.String(), "room_execution_changed") {
		t.Fatal("two replies must compete for the same execution")
	}
	var response struct {
		Execution roomExecutionStatusDTO
		Inputs    roomInputsDTO
	}
	if err := json.Unmarshal(accepted.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	winner := response.Execution.ParticipantName
	next := completedRoomHTTP(t, handler, accepted.Header().Get("Location"), bia.ResumeToken)
	if next.Status.ID == before.Status.ID || next.Snapshot.Source != source || next.Snapshot.InputsRevision != 1 ||
		!reflect.DeepEqual(next.Snapshot.Inputs, []string{winner}) || next.Result.Output != winner+"\n" {
		t.Fatalf("new execution: %+v", next)
	}
	if response.Inputs.Revision != 1 || !reflect.DeepEqual(response.Inputs.Inputs, next.Snapshot.Inputs) {
		t.Fatalf("changed room inputs: %+v", response.Inputs)
	}
}

func TestExecutionBudgetSharedByRoomAndHTTP(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "caminho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	catalog, submissions := challenges.NewSQLite(db), attempts.NewSQLite(db)
	challenge, err := catalog.Create(t.Context(), challenges.Values{Title: "Teste", Description: "Escreva zero.",
		TestCases: []challenges.TestCase{{ExpectedOutput: "0\n"}}})
	if err != nil {
		t.Fatal(err)
	}
	budget := execution.NewBudget(1)
	manager := rooms.NewManagerWithExecutionBudget(budget)
	defer manager.Shutdown(context.Background())
	room, err := manager.Create()
	if err != nil {
		t.Fatal(err)
	}
	member, err := manager.Join(room.AccessCode, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	workerCanFinish := make(chan struct{})
	var release sync.Once
	defer release.Do(func() { close(workerCanFinish) })
	run, err := manager.StartExecution(room.RoomID, member.ResumeToken, "", 0, func(ctx context.Context, source string, inputs []string) execution.Result {
		<-workerCanFinish
		return execution.NewService(func(event caminho.Event) (any, error) { return mapEvent(event), nil }).Execute(ctx, source, inputs)
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	RegisterRooms(mux, manager)
	mux.Handle("/", newHandler(catalog, submissions, nil, budget, NewLocalRunner()))
	base := "/api/challenges/" + challenge.ID
	for _, path := range []string{"/api/execute", base + "/evaluate", base + "/attempts"} {
		w := roomCall(mux, "POST", path, "", `{"source":"escreva 0"}`)
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "1" || !strings.Contains(w.Body.String(), "execution_busy") {
			t.Fatalf("path=%s status=%d body=%s", path, w.Code, w.Body.String())
		}
	}
	items, err := submissions.List(t.Context(), challenge.ID, 20, 0)
	if err != nil || len(items) != 0 {
		t.Fatalf("failed admission wrote an attempt: %v %v", items, err)
	}
	release.Do(func() { close(workerCanFinish) })
	completedRoomHTTP(t, mux, "/api/rooms/"+room.RoomID+"/executions/"+run.ID, member.ResumeToken)
	if w := roomCall(mux, "POST", base+"/attempts", "", `{"source":"escreva 0"}`); w.Code != http.StatusCreated {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestRoomInputsHTTPValidationAndLimits(t *testing.T) {
	_, h, r, a, b := roomHTTP(t, nil)
	path := "/api/rooms/" + r.RoomID + "/inputs"
	w := roomCall(h, "GET", path, a.ResumeToken, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"inputs":[]`) {
		t.Fatal(w.Body.String())
	}
	values := []string{"", "  á a\u0301 😀\n "}
	w = roomCall(h, "PUT", path, a.ResumeToken, roomBody(map[string]any{"revision": 0, "inputs": values}))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var read roomInputsDTO
	json.Unmarshal(roomCall(h, "GET", path, b.ResumeToken, "").Body.Bytes(), &read)
	if read.Revision != 1 || !reflect.DeepEqual(values, read.Inputs) {
		t.Fatal(read)
	}
	if w := roomCall(h, "PUT", path, b.ResumeToken, `{"revision":0,"inputs":[]}`); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	cases := []struct {
		body   string
		status int
	}{
		{`null`, 400}, {`{}`, 400}, {`{"revision":1}`, 400}, {`{"revision":null,"inputs":[]}`, 400},
		{`{"revision":1,"inputs":null}`, 400}, {`{"revision":1,"inputs":[null]}`, 400},
		{`{"revision":1,"inputs":[1]}`, 400}, {`{"revision":-1,"inputs":[]}`, 400}, {`{"revision":1,"inputs":[],"id":"x"}`, 400},
		{`{"revision":1,"inputs":[]} {}`, 400}, {"{\"revision\":1,\"inputs\":[\"\xff\"]}", 400},
		{roomBody(map[string]any{"revision": 1, "inputs": make([]string, 257)}), 413},
		{roomBody(map[string]any{"revision": 1, "inputs": []string{strings.Repeat("é", 2049)}}), 413},
		{strings.Repeat(" ", MaxRequestBytes) + `{}`, 413},
	}
	for i, tt := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			w := roomCall(h, "PUT", path, a.ResumeToken, tt.body)
			if w.Code != tt.status {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
		})
	}
	var after roomInputsDTO
	json.Unmarshal(roomCall(h, "GET", path, b.ResumeToken, "").Body.Bytes(), &after)
	if !reflect.DeepEqual(read, after) {
		t.Fatal("rejected body mutated inputs")
	}
	if w := roomCall(h, "DELETE", path, a.ResumeToken, ""); w.Code != 405 {
		t.Fatal(w.Code)
	}
	request := httptest.NewRequest("PUT", path, strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "text/plain")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, request)
	if w.Code != 415 {
		t.Fatal(w.Code)
	}
}

func TestSharedExecutionHTTPContractAndRequestContext(t *testing.T) {
	m, h, r, a, b := roomHTTP(t, nil)
	source := "var valor: numero\nleia valor\nescreva valor * 2"
	roomCode(t, m, r, a, source)
	base := "/api/rooms/" + r.RoomID
	if w := roomCall(h, "GET", base+"/executions", a.ResumeToken, ""); w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "POST" {
		t.Fatal(w.Code, w.Header())
	}
	if w := roomCall(h, "GET", base+"/workspace", a.ResumeToken, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"execution":null`) {
		t.Fatal(w.Body.String())
	}
	w := roomCall(h, "PUT", base+"/inputs", a.ResumeToken, `{"revision":0,"inputs":["5"]}`)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	for _, body := range []string{`{"expectedSource":"old","inputsRevision":1}`, roomBody(map[string]any{"expectedSource": source, "inputsRevision": 0})} {
		if w := roomCall(h, "POST", base+"/executions", a.ResumeToken, body); w.Code != 409 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for _, body := range []string{`null`, `{}`, `{"expectedSource":null,"inputsRevision":1}`, `{"expectedSource":"","inputsRevision":null}`, `{"source":"escreva 2","inputsRevision":1}`} {
		if w := roomCall(h, "POST", base+"/executions", a.ResumeToken, body); w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest("POST", base+"/executions", strings.NewReader(roomBody(map[string]any{"expectedSource": source, "inputsRevision": 1}))).WithContext(ctx)
	request.Header.Set("Authorization", "Bearer "+a.ResumeToken)
	request.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, request)
	if w.Code != 202 || w.Header().Get("Location") == "" {
		t.Fatal(w.Code, w.Body.String())
	}
	value := completedRoomHTTP(t, h, w.Header().Get("Location"), b.ResumeToken)
	if value.Result.Output != "10\n" || !value.Result.Succeeded || value.Result.InputsConsumed != 1 || value.Result.InputsRemaining != 0 || len(value.Result.Events) == 0 || value.Snapshot.Source != source || !reflect.DeepEqual(value.Snapshot.Inputs, []string{"5"}) {
		t.Fatalf("result=%+v", value)
	}
	light := roomCall(h, "GET", base+"/workspace", b.ResumeToken, "")
	for _, field := range []string{`"snapshot"`, `"source"`, `"events"`, `"result"`} {
		if strings.Contains(light.Body.String(), field) {
			t.Fatal("heavy data in status", light.Body.String())
		}
	}
	if w := roomCall(h, "POST", base+"/executions/unknown/cancel", b.ResumeToken, ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := roomCall(h, "GET", base+"/executions/"+value.Status.ID, "bad", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := roomCall(h, "GET", "/api/rooms/unknown/inputs", a.ResumeToken, ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	// Existing individual contract remains independent of shared room inputs.
	w = roomCall(h, "POST", "/api/execute", "", roomBody(map[string]any{"source": source, "inputs": []string{"8"}}))
	var single executeResponse
	json.Unmarshal(w.Body.Bytes(), &single)
	if w.Code != 200 || single.Output != "16\n" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestConcurrentHTTPSharedExecutionAndCancelByOtherParticipant(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	svc := execution.NewService(func(e caminho.Event) (any, error) {
		once.Do(func() { close(entered); <-release })
		return mapEvent(e), nil
	})
	m, h, r, a, b := roomHTTP(t, svc)
	roomCode(t, m, r, a, "escreva 1")
	path := "/api/rooms/" + r.RoomID + "/executions"
	body := `{"expectedSource":"escreva 1","inputsRevision":0}`
	start := make(chan struct{})
	type response struct {
		recorder    *httptest.ResponseRecorder
		participant rooms.Membership
	}
	responses := make(chan response, 2)
	for _, p := range []rooms.Membership{a, b} {
		go func(p rooms.Membership) {
			<-start
			responses <- response{roomCall(h, "POST", path, p.ResumeToken, body), p}
		}(p)
	}
	close(start)
	first, second := <-responses, <-responses
	if first.recorder.Code != 202 {
		first, second = second, first
	}
	if first.recorder.Code != 202 || second.recorder.Code != 409 {
		t.Fatalf("admissions: %d %d", first.recorder.Code, second.recorder.Code)
	}
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("event gate timeout")
	}
	observer := second.participant
	location := first.recorder.Header().Get("Location")
	if c := roomCall(h, "POST", location+"/cancel", observer.ResumeToken, ""); c.Code != 200 || !strings.Contains(c.Body.String(), "cancelling") {
		t.Fatal(c.Code, c.Body.String())
	}
	if c := roomCall(h, "POST", path, observer.ResumeToken, body); c.Code != 409 {
		t.Fatal("cancelling released slot", c.Code)
	}
	close(release)
	value := completedRoomHTTP(t, h, location, observer.ResumeToken)
	if !value.Result.Cancelled || value.Result.Error == nil || value.Result.Error.Code != "cancelled" || value.Status.CancellationReason != "cancelled" {
		t.Fatalf("cancel=%+v", value)
	}
}

func TestConcurrentSharedInputHTTP(t *testing.T) {
	_, h, r, a, b := roomHTTP(t, nil)
	path := "/api/rooms/" + r.RoomID + "/inputs"
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for _, p := range []rooms.Membership{a, b} {
		go func(p rooms.Membership) {
			<-start
			responses <- roomCall(h, "PUT", path, p.ResumeToken, roomBody(map[string]any{"revision": 0, "inputs": []string{p.Name}}))
		}(p)
	}
	close(start)
	one, two := <-responses, <-responses
	if one.Code != 200 {
		one, two = two, one
	}
	if one.Code != 200 || two.Code != 409 {
		t.Fatal(one.Code, two.Code)
	}
	if got := roomCall(h, "GET", path, a.ResumeToken, ""); got.Body.String() != one.Body.String() {
		t.Fatal("winning update not preserved", got.Body.String(), one.Body.String())
	}
}

func TestRoomInputsExactLimitsAndHTTPBody(t *testing.T) {
	_, h, r, a, _ := roomHTTP(t, nil)
	path := "/api/rooms/" + r.RoomID + "/inputs"
	maximumTotal := make([]string, 16)
	for i := range maximumTotal {
		maximumTotal[i] = strings.Repeat("a", 4096)
	}
	valid := [][]string{make([]string, 256), {strings.Repeat("é", 2048)}, maximumTotal, {}, {""}}
	for revision, values := range valid {
		w := roomCall(h, "PUT", path, a.ResumeToken, roomBody(map[string]any{"revision": revision, "inputs": values}))
		if w.Code != 200 {
			t.Fatalf("exact limit %d: %d %s", revision, w.Code, w.Body.String())
		}
		var value roomInputsDTO
		if err := json.Unmarshal(w.Body.Bytes(), &value); err != nil || value.Revision != uint64(revision+1) || value.Inputs == nil || len(value.Inputs) != len(values) {
			t.Fatal(value, err)
		}
	}
	tooManyBytes := append(append([]string{}, maximumTotal...), "a")
	w := roomCall(h, "PUT", path, a.ResumeToken, roomBody(map[string]any{"revision": len(valid), "inputs": tooManyBytes}))
	if w.Code != 413 || !strings.Contains(w.Body.String(), "inputs_too_large") {
		t.Fatal(w.Code, w.Body.String())
	}
	// Decoded inputs fit, but JSON escapes exceed the independent body limit.
	escaped := make([]string, 16)
	for i := range escaped {
		escaped[i] = strings.Repeat("\x00", 4096)
	}
	w = roomCall(h, "PUT", path, a.ResumeToken, roomBody(map[string]any{"revision": len(valid), "inputs": escaped}))
	if w.Code != 413 || !strings.Contains(w.Body.String(), "request_too_large") {
		t.Fatal(w.Code, w.Body.String())
	}
	w = roomCall(h, "POST", "/api/execute", "", `{"source":"var valor: texto\nleia valor","inputs":[null]}`)
	if w.Code != 400 {
		t.Fatal("individual execution accepted null input", w.Code, w.Body.String())
	}
}
