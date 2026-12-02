package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/database"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/ppp16bit/descompila/backend/internal/layouts"
	"github.com/ppp16bit/descompila/backend/internal/programs"
	"github.com/ppp16bit/descompila/backend/internal/progress"
	"github.com/ppp16bit/descompila/backend/internal/rooms"
)

type authorshipAPI struct {
	db        *database.SQLite
	accounts  *identity.Service
	rooms     *rooms.Manager
	server    *httptest.Server
	closeOnce sync.Once
}

func newAuthorshipAPI(t *testing.T, path string) *authorshipAPI {
	t.Helper()
	db, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	budget := execution.NewBudget(execution.MaxConcurrentRuns)
	h := &authorshipAPI{db: db, accounts: identity.NewService(identity.NewSQLite(db)), rooms: rooms.NewManagerWithExecutionBudget(budget)}
	mux := http.NewServeMux()
	options := IdentityOptions{OnSessionEnd: h.rooms.LeaveSession}
	mux.Handle("/", NewHandlerWithIdentity(programs.NewSQLite(db), challenges.NewSQLite(db), attempts.NewSQLite(db), h.accounts, options, budget))
	RegisterIdentity(mux, h.accounts, options)
	RegisterRoomsWithIdentity(mux, h.rooms, h.accounts, options)
	RegisterProfile(mux, identity.NewSQLite(db), h.accounts, options)
	RegisterProgress(mux, progress.NewSQLite(db), h.accounts, options)
	RegisterLayouts(mux, layouts.NewSQLite(db), h.accounts, options)
	h.server = httptest.NewServer(mux)
	t.Cleanup(func() { h.close(t) })
	return h
}

func (h *authorshipAPI) close(t *testing.T) {
	t.Helper()
	h.closeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := h.rooms.Shutdown(ctx); err != nil {
			t.Error(err)
		}
		h.server.Close()
		if err := h.db.Close(); err != nil {
			t.Error(err)
		}
	})
}

func (h *authorshipAPI) call(t *testing.T, client *http.Client, method, path, token string, body any, want int, extra ...map[string]string) []byte {
	t.Helper()
	var input io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		input = strings.NewReader(string(encoded))
	}
	r, err := http.NewRequest(method, h.server.URL+path, input)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set("Origin", h.server.URL)
	for _, headers := range extra {
		for key, value := range headers {
			r.Header.Set(key, value)
		}
	}
	response, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != want {
		t.Fatalf("%s %s status=%d body=%s err=%v", method, path, response.StatusCode, data, err)
	}
	return data
}

func (h *authorshipAPI) login(t *testing.T, client *http.Client, name string) {
	t.Helper()
	h.call(t, client, "POST", "/api/auth/login", "", map[string]string{"name": name, "password": accessPassword}, 200)
}

func (h *authorshipAPI) account(t *testing.T, name string, role identity.Role) (identity.User, *http.Client) {
	t.Helper()
	user, err := h.accounts.Register(t.Context(), name, accessPassword, role)
	if err != nil {
		t.Fatal(err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	h.login(t, client, name)
	return user, client
}

func (h *authorshipAPI) challenge(t *testing.T) challenges.Challenge {
	t.Helper()
	challenge, err := challenges.NewSQLite(h.db).Create(t.Context(), challenges.Values{
		Title: "Dobro", Description: "Leia um número e mostre o dobro.", InitialSource: "não copiar para a tentativa",
		TestCases: []challenges.TestCase{{Inputs: []string{"5"}, ExpectedOutput: "10\n"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return challenge
}

func decodeAuthorship[T any](t *testing.T, data []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(string(data), err)
	}
	return value
}

func TestCatalogIsReadOnlyForStudentsAndTeachers(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "catalog.db"))
	exercise := h.challenge(t)
	path := "/api/challenges/" + exercise.ID
	changes := map[string]any{
		"title": "Outro exercício", "description": "Some os números.", "initialSource": "",
		"testCases": []map[string]any{{"inputs": []string{}, "expectedOutput": "0\n"}},
	}
	for _, role := range []identity.Role{identity.RoleStudent, identity.RoleTeacher} {
		t.Run(string(role), func(t *testing.T) {
			_, client := h.account(t, string(role), role)
			h.call(t, client, http.MethodPost, "/api/challenges", "", changes, http.StatusMethodNotAllowed)
			h.call(t, client, http.MethodPut, path, "", changes, http.StatusMethodNotAllowed)
			h.call(t, client, http.MethodDelete, path, "", nil, http.StatusMethodNotAllowed)
			h.call(t, client, http.MethodPatch, path+"/status", "", map[string]string{"status": "archived"}, http.StatusNotFound)
			got := decodeAuthorship[challengeDTO](t, h.call(t, client, http.MethodGet, path, "", nil, http.StatusOK))
			if got.Title != exercise.Title || got.Status != challenges.StatusActive {
				t.Fatalf("alteração no catálogo: %+v", got)
			}
		})
	}
}

func TestAttemptHistoryIsPrivateToItsAuthor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "authorship.db")
	h := newAuthorshipAPI(t, path)
	ana, a := h.account(t, "Ana", identity.RoleStudent)
	bia, b := h.account(t, "Bia", identity.RoleTeacher)
	guest := &http.Client{Timeout: 10 * time.Second}
	challenge := h.challenge(t)
	target := "/api/challenges/" + challenge.ID + "/attempts"
	source := "var n: numero\nleia n\nescreva n * 2\n"
	var ids []string
	for _, value := range []struct {
		client *http.Client
		user   *identity.User
	}{{a, &ana}, {b, &bia}, {guest, nil}} {
		attempt := decodeAuthorship[attemptDTO](t, h.call(t, value.client, "POST", target, "", map[string]string{"source": source}, 201))
		if attempt.Source != source || len(attempt.Results) != 1 || attempt.Results[0].Output != "10\n" {
			t.Fatal(attempt)
		}
		if value.user == nil {
			if attempt.Author != nil {
				t.Fatal("guest attributed to an account")
			}
		} else if attempt.Author == nil || attempt.Author.UserID != value.user.ID || attempt.Author.Name != value.user.Name {
			t.Fatal(attempt.Author)
		}
		ids = append(ids, attempt.ID)
	}
	for _, entry := range []struct {
		client     *http.Client
		own, other int
		userID     string
	}{{a, 0, 1, ana.ID}, {b, 1, 0, bia.ID}} {
		list := decodeAuthorship[attemptListDTO](t, h.call(t, entry.client, "GET", target, "", nil, 200))
		if len(list.Items) != 1 || list.Items[0].ID != ids[entry.own] || list.Items[0].Author == nil || list.Items[0].Author.UserID != entry.userID {
			t.Fatal("attempt history mixed accounts", list)
		}
		prefix := "/api/attempts/"
		h.call(t, entry.client, "GET", prefix+ids[entry.own], "", nil, 200)
		missing := h.call(t, entry.client, "GET", prefix+"missing", "", nil, 404)
		for _, id := range []string{ids[entry.other], ids[2]} {
			got := h.call(t, entry.client, "GET", prefix+id, "", nil, 404)
			if string(got) != string(missing) {
				t.Fatal("private attempt differs from a missing attempt", string(got))
			}
		}
	}
	h.call(t, b, "GET", target+"?userId="+ana.ID, "", nil, 400)
	h.call(t, b, "GET", "/api/attempts/"+ids[0], "", nil, 404, map[string]string{"X-User-ID": ana.ID})
	for _, path := range []string{target, "/api/attempts/" + ids[0], "/api/attempts/" + ids[2]} {
		h.call(t, guest, "GET", path, "", nil, 401)
	}
	reviewPath := "/api/attempts/" + ids[0] + "/review"
	created := decodeAuthorship[reviewDTO](t, h.call(t, a, "PUT", reviewPath, "", map[string]string{"reviewerName": "Bia", "comment": "Primeira versão", "verdict": "approved"}, 201))
	if created.ReviewerName != "Ana" || created.ReviewerUserID == nil || *created.ReviewerUserID != ana.ID {
		t.Fatal("client chose reviewer identity", created)
	}
	updated := decodeAuthorship[reviewDTO](t, h.call(t, a, "PUT", reviewPath, "", map[string]string{"comment": "Atualizada pela autora", "verdict": "needs_revision"}, 200))
	if updated.CreatedAt != created.CreatedAt || updated.ReviewerUserID == nil || *updated.ReviewerUserID != ana.ID {
		t.Fatal(updated)
	}
	spoofed := map[string]string{"reviewerName": "Ana", "comment": "Tentativa de sobrescrita", "verdict": "approved"}
	h.call(t, b, "GET", reviewPath, "", nil, 404)
	h.call(t, b, "PUT", reviewPath, "", spoofed, 404)
	h.call(t, guest, "GET", reviewPath, "", nil, 401)
	h.call(t, guest, "PUT", reviewPath, "", spoofed, 401)
	guestReviewPath := "/api/attempts/" + ids[2] + "/review"
	legacy, _, err := attempts.NewSQLite(h.db).PutReview(t.Context(), ids[2], attempts.ReviewValues{
		ReviewerName: ana.Name, Comment: "Parecer sem conta", Verdict: attempts.VerdictApproved,
	})
	if err != nil || legacy.ReviewerUserID != "" {
		t.Fatal("legacy review fixture", legacy, err)
	}
	h.call(t, a, "GET", guestReviewPath, "", nil, 404)
	h.call(t, a, "PUT", guestReviewPath, "", spoofed, 404)
	h.close(t)
	reopened := newAuthorshipAPI(t, path)
	got := decodeAuthorship[attemptDTO](t, reopened.call(t, a, "GET", "/api/attempts/"+ids[0], "", nil, 200))
	if got.Author == nil || got.Author.UserID != ana.ID || got.Review == nil || !reflect.DeepEqual(*got.Review, updated) || got.Results[0].Output != "10\n" {
		t.Fatal(got)
	}
	reopened.call(t, a, "GET", guestReviewPath, "", nil, 404)
}

func TestAuthorshipHTTPRejectsIdentitySpoofingAndInvalidSessions(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "accounts.db"))
	ana, a := h.account(t, "Ana", identity.RoleStudent)
	bia, b := h.account(t, "Bia", identity.RoleTeacher)
	guest := &http.Client{Timeout: 10 * time.Second}
	challenge := h.challenge(t)
	target := "/api/challenges/" + challenge.ID + "/attempts"
	for _, field := range []string{"userId", "author", "authorUserId", "role"} {
		h.call(t, a, "POST", target, "", map[string]any{"source": "escreva 10", field: bia.ID}, 400)
	}
	accepted := decodeAuthorship[attemptDTO](t, h.call(t, b, "POST", target, "", map[string]string{"source": "escreva 10"}, 201, map[string]string{"X-User-ID": ana.ID, "X-Role": "professor"}))
	if accepted.Author == nil || accepted.Author.UserID != bia.ID {
		t.Fatal("headers established identity")
	}
	reviewPath := "/api/attempts/" + accepted.ID + "/review"
	h.call(t, a, "PUT", reviewPath, "", map[string]string{"reviewerUserId": bia.ID, "comment": "Spoof", "verdict": "approved"}, 400)
	h.call(t, a, "POST", target, "", map[string]string{"source": "escreva 10"}, 403, map[string]string{"Origin": "https://attacker.test"})
	h.call(t, a, "PUT", reviewPath, "", map[string]string{"comment": "Cross origin", "verdict": "approved"}, 403, map[string]string{"Origin": "https://attacker.test"})
	if _, err := h.db.SQL().Exec("UPDATE user_sessions SET created_at=1,expires_at=2 WHERE user_id=?", ana.ID); err != nil {
		t.Fatal(err)
	}
	for _, op := range []struct {
		method, path string
		body         any
	}{
		{"POST", target, map[string]string{"source": "escreva 10"}},
		{"GET", target, nil},
		{"GET", "/api/attempts/" + accepted.ID, nil},
		{"GET", reviewPath, nil},
		{"PUT", reviewPath, map[string]string{"comment": "Invalid session", "verdict": "approved"}},
		{"POST", "/api/rooms/join", map[string]string{"accessCode": "none", "name": "Ana"}},
	} {
		h.call(t, a, op.method, op.path, "", op.body, 401)
	}
	// Revoked cookie still present in a request must not become a guest write.
	if _, err := h.db.SQL().Exec("DELETE FROM user_sessions WHERE user_id=?", bia.ID); err != nil {
		t.Fatal(err)
	}
	h.call(t, b, "POST", target, "", map[string]string{"source": "escreva 10"}, 401)
	for _, value := range []string{"caminho_session", "caminho_session=", "caminho_session=bad\\value", "caminho_session=bad; caminho_session=other"} {
		h.call(t, guest, "POST", target, "", map[string]string{"source": "escreva 10"}, 401, map[string]string{"Cookie": value})
	}
	var count int
	if err := h.db.SQL().QueryRow("SELECT count(*) FROM attempts").Scan(&count); err != nil || count != 1 {
		t.Fatal("rejected writes created attempts", count, err)
	}
	if err := h.db.SQL().QueryRow("SELECT count(*) FROM attempt_reviews").Scan(&count); err != nil || count != 0 {
		t.Fatal("rejected write created review", count, err)
	}
	// No cookie remains compatible with intentional guest use.
	created := decodeAuthorship[attemptDTO](t, h.call(t, guest, "POST", target, "", map[string]string{"source": "escreva 10"}, 201))
	if created.Author != nil {
		t.Fatal("guest acquired a stale actor")
	}
}

func TestAccountBoundRoomHTTPAndGuestIndependence(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "rooms.db"))
	ana, a := h.account(t, "Ana", identity.RoleStudent)
	bia, b := h.account(t, "Bia", identity.RoleTeacher)
	guest := &http.Client{Timeout: 10 * time.Second}
	room := decodeAuthorship[roomIdentityDTO](t, h.call(t, guest, "POST", "/api/rooms", "", nil, 201))
	join := func(client *http.Client, name string) membershipDTO {
		return decodeAuthorship[membershipDTO](t, h.call(t, client, "POST", "/api/rooms/join", "", map[string]string{"accessCode": room.AccessCode, "name": name}, 200))
	}
	g := join(guest, "Ana")
	ma := join(a, "Bia")
	mb := decodeAuthorship[membershipDTO](t, h.call(t, b, "POST", "/api/rooms/join", "", map[string]string{"accessCode": room.AccessCode}, 200))
	if g.UserID != nil || ma.UserID == nil || *ma.UserID != ana.ID || ma.Name != "Ana" || mb.UserID == nil || *mb.UserID != bia.ID {
		t.Fatal(g, ma, mb)
	}
	base := "/api/rooms/" + room.RoomID
	h.call(t, guest, "GET", base, ma.ResumeToken, nil, 401)
	for _, op := range []struct {
		method, path string
		body         any
	}{
		{"GET", base, nil}, {"GET", base + "/inputs", nil},
		{"PUT", base + "/inputs", map[string]any{"revision": 0, "inputs": []string{"5"}}},
		{"GET", base + "/executions", nil}, {"POST", base + "/executions", map[string]any{"expectedSource": "", "inputsRevision": 0}},
		{"GET", base + "/executions/missing", nil}, {"POST", base + "/executions/missing/cancel", nil}, {"POST", base + "/leave", nil},
	} {
		h.call(t, b, op.method, op.path, ma.ResumeToken, op.body, 401)
	}
	state := decodeAuthorship[struct {
		Participants []participantDTO `json:"participants"`
	}](t, h.call(t, a, "GET", base, g.ResumeToken, nil, 200))
	if len(state.Participants) != 3 {
		t.Fatal(state)
	}
	for _, p := range state.Participants {
		if p.ParticipantID == g.ParticipantID && p.UserID != nil {
			t.Fatal("guest was adopted on authenticated request")
		}
	}
	unchanged := decodeAuthorship[roomInputsDTO](t, h.call(t, b, "GET", base+"/inputs", mb.ResumeToken, nil, 200))
	if unchanged.Revision != 0 || len(unchanged.Inputs) != 0 {
		t.Fatal("rejected requests modified inputs", unchanged)
	}
	inputs := decodeAuthorship[roomInputsDTO](t, h.call(t, a, "PUT", base+"/inputs", ma.ResumeToken, map[string]any{"revision": 0, "inputs": []string{"5"}}, 200))
	other := decodeAuthorship[roomInputsDTO](t, h.call(t, b, "GET", base+"/inputs", mb.ResumeToken, nil, 200))
	if !reflect.DeepEqual(inputs, other) {
		t.Fatal("inputs are not common", inputs, other)
	}
	status := decodeAuthorship[roomExecutionStatusDTO](t, h.call(t, a, "POST", base+"/executions", ma.ResumeToken, map[string]any{"expectedSource": "", "inputsRevision": inputs.Revision}, 202))
	if status.UserID == nil || *status.UserID != ana.ID || status.ParticipantName != "Ana" {
		t.Fatal(status)
	}
	h.call(t, a, "POST", base+"/leave", ma.ResumeToken, nil, 204)
	result := decodeAuthorship[roomExecutionDTO](t, h.call(t, b, "GET", base+"/executions/"+status.ID, mb.ResumeToken, nil, 200))
	if result.Status.UserID == nil || *result.Status.UserID != ana.ID {
		t.Fatal("leaving changed execution author")
	}
	h.call(t, b, "POST", "/api/auth/logout", "", nil, 204)
	h.call(t, b, "GET", base, mb.ResumeToken, nil, 401)
	h.login(t, b, "Bia")
	h.call(t, b, "GET", base, mb.ResumeToken, nil, 401)
	rejoined := joinChatRoom(t, h, b, room.AccessCode, "Bia")
	h.call(t, b, "GET", base, rejoined.ResumeToken, nil, 200)
}

func TestAuthorshipStorageFailureDoesNotDowngradeToGuest(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "failed-session.db"))
	_, a := h.account(t, "Ana", identity.RoleStudent)
	guest := &http.Client{Timeout: 10 * time.Second}
	challenge := h.challenge(t)
	target := "/api/challenges/" + challenge.ID + "/attempts"
	existing := decodeAuthorship[attemptDTO](t, h.call(t, guest, "POST", target, "", map[string]string{"source": "escreva 10"}, 201))
	if _, err := h.db.SQL().Exec("DROP TABLE user_sessions"); err != nil {
		t.Fatal(err)
	}
	h.call(t, a, "POST", target, "", map[string]string{"source": "escreva 10"}, 500)
	h.call(t, a, "PUT", "/api/attempts/"+existing.ID+"/review", "", map[string]string{"comment": "Cannot authenticate", "verdict": "approved"}, 500)
	h.call(t, a, "POST", "/api/rooms/join", "", map[string]string{"accessCode": "none", "name": "Ana"}, 500)
	var count int
	if err := h.db.SQL().QueryRow("SELECT count(*) FROM attempts").Scan(&count); err != nil || count != 1 {
		t.Fatal("failed authentication created an anonymous attempt", count, err)
	}
	if err := h.db.SQL().QueryRow("SELECT count(*) FROM attempt_reviews").Scan(&count); err != nil || count != 0 {
		t.Fatal("failed authentication created a review", count, err)
	}
}
