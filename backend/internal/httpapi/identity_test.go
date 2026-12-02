package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/database"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/ppp16bit/descompila/backend/internal/programs"
	"github.com/ppp16bit/descompila/backend/internal/rooms"
)

const accessPassword = "uma senha longa <3"

func newIdentityHandler(t *testing.T, options IdentityOptions) (*http.ServeMux, *database.SQLite, *identity.Service) {
	t.Helper()
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mux := http.NewServeMux()
	service := identity.NewService(identity.NewSQLite(db))
	mux.Handle("/", NewHandlerWithIdentity(programs.NewSQLite(db), challenges.NewSQLite(db), attempts.NewSQLite(db), service, options, execution.NewBudget(execution.MaxConcurrentRuns)))
	RegisterIdentity(mux, service, options)
	return mux, db, service
}

func identityRequest(t *testing.T, handler http.Handler, method, path, body string, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	for key, value := range headers {
		r.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestIdentityRealHTTPTwoAccountsAndCookieLifecycle(t *testing.T) {
	const boundaryPassword = "Caminho❤"
	mux, db, _ := newIdentityHandler(t, IdentityOptions{})
	manager := rooms.NewManager()
	defer manager.Shutdown(context.Background())
	RegisterRooms(mux, manager)
	server := httptest.NewServer(mux)
	defer server.Close()
	newClient := func() *http.Client {
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Client{Jar: jar, Timeout: 10 * time.Second}
	}
	ana, pedro := newClient(), newClient()
	request := func(client *http.Client, method, path string, body any, want int) (*http.Response, []byte) {
		t.Helper()
		var input []byte
		if body != nil {
			var err error
			input, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		r, err := http.NewRequest(method, server.URL+path, bytes.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}
		if body != nil {
			r.Header.Set("Content-Type", "application/json")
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
		return response, data
	}
	for _, value := range []struct {
		client     *http.Client
		name, role string
	}{{ana, "Ana", "aluno"}, {pedro, "Pedro", "professor"}} {
		response, data := request(value.client, "POST", "/api/auth/register", map[string]string{"name": value.name, "password": boundaryPassword, "role": value.role}, 201)
		var result struct {
			User userDTO `json:"user"`
		}
		if err := json.Unmarshal(data, &result); err != nil || result.User.Name != value.name || string(result.User.Role) != value.role || result.User.ID == "" {
			t.Fatal(string(data), err)
		}
		if len(response.Cookies()) != 0 {
			t.Fatal("registration implicitly logged in")
		}
		request(value.client, "GET", "/api/auth/session", nil, 401)
	}
	login, firstBody := request(ana, "POST", "/api/auth/login", map[string]string{"name": "ANA", "password": boundaryPassword}, 200)
	first := login.Cookies()[0]
	if first.Name != SessionCookieName || !first.HttpOnly || first.Secure || first.Path != "/api" || first.Domain != "" || first.SameSite != http.SameSiteLaxMode || first.MaxAge != int(identity.SessionLifetime.Seconds()) {
		t.Fatalf("unsafe cookie attributes: name=%s path=%s", first.Name, first.Path)
	}
	if login.Header.Get("Cache-Control") != "no-store" || strings.Contains(string(firstBody), first.Value) || strings.Contains(string(firstBody), "password") || strings.Contains(string(firstBody), "token") {
		t.Fatal("session response exposed a credential or may be cached")
	}
	_, pedroBody := request(pedro, "POST", "/api/auth/login", map[string]string{"name": "Pedro", "password": boundaryPassword}, 200)
	var anaSession, pedroSession sessionDTO
	if err := json.Unmarshal(firstBody, &anaSession); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(pedroBody, &pedroSession); err != nil {
		t.Fatal(err)
	}
	if anaSession.User.ID == pedroSession.User.ID {
		t.Fatal("accounts share an identity")
	}
	_, current := request(ana, "GET", "/api/auth/session", nil, 200)
	if string(current) != string(firstBody) {
		t.Fatal("canonical identity changed")
	}
	_, wrong := request(ana, "POST", "/api/auth/login", map[string]string{"name": "Ana", "password": "outra senha longa"}, 401)
	_, missing := request(ana, "POST", "/api/auth/login", map[string]string{"name": "Inexistente", "password": boundaryPassword}, 401)
	if !bytes.Equal(wrong, missing) {
		t.Fatal("login discloses whether account exists")
	}
	request(ana, "GET", "/api/auth/session", nil, 200)
	rotated, _ := request(ana, "POST", "/api/auth/login", map[string]string{"name": "Ana", "password": boundaryPassword}, 200)
	if rotated.Cookies()[0].Value == first.Value {
		t.Fatal("session token was not rotated")
	}
	old := identityRequest(t, mux, "GET", "/api/auth/session", "", first, nil)
	if old.Code != 401 {
		t.Fatal("rotated credential remained valid", old.Code)
	}
	logout, _ := request(ana, "POST", "/api/auth/logout", nil, 204)
	if len(logout.Cookies()) != 1 || logout.Cookies()[0].MaxAge != -1 {
		t.Fatal("logout did not remove browser cookie")
	}
	request(ana, "GET", "/api/auth/session", nil, 401)
	request(ana, "POST", "/api/auth/logout", nil, 204)
	_, stillPedro := request(pedro, "GET", "/api/auth/session", nil, 200)
	if !bytes.Equal(stillPedro, pedroBody) {
		t.Fatal("logout affected another account")
	}
	var count int
	if err := db.SQL().QueryRow("SELECT count(*) FROM user_sessions").Scan(&count); err != nil || count != 1 {
		t.Fatal("logout was not persisted", count, err)
	}

	// Existing guest execution and room contracts still work in this composition.
	_, result := request(ana, "POST", "/api/execute", map[string]any{"source": "var n: numero\nleia n\nescreva \"Dobro: ${n * 2}\"\n", "inputs": []string{"5"}}, 200)
	var executed executeResponse
	if err := json.Unmarshal(result, &executed); err != nil || executed.Output != "Dobro: 10\n" || !executed.Succeeded {
		t.Fatal("individual execution regression", string(result), err)
	}
	_, room := request(ana, "POST", "/api/rooms", nil, 201)
	var created roomIdentityDTO
	if err := json.Unmarshal(room, &created); err != nil {
		t.Fatal(err)
	}
	_, member := request(ana, "POST", "/api/rooms/join", map[string]string{"accessCode": created.AccessCode, "name": "Convidado"}, 200)
	if !strings.Contains(string(member), "resumeToken") {
		t.Fatal("room membership regression")
	}
}

func TestIdentityHTTPValidation(t *testing.T) {
	for _, value := range []struct {
		name, path, body string
		status           int
		code             string
	}{
		{"malformed", "register", `{`, 400, "invalid_json"},
		{"null", "register", `null`, 400, "missing_credentials"},
		{"array", "register", `[]`, 400, "invalid_json"},
		{"multiple", "register", `{} {}`, 400, "invalid_json"},
		{"unknown", "register", `{"name":"Ana","password":"uma senha longa <3","role":"aluno","id":"other"}`, 400, "invalid_json"},
		{"spoof authority", "register", `{"name":"Ana","password":"uma senha longa <3","role":"aluno","isAdmin":true}`, 400, "invalid_json"},
		{"missing", "register", `{"name":"Ana"}`, 400, "missing_credentials"},
		{"null role", "register", `{"name":"Ana","password":"uma senha longa <3","role":null}`, 400, "missing_credentials"},
		{"name wrong type", "register", `{"name":1,"password":"uma senha longa <3","role":"aluno"}`, 400, "invalid_json"},
		{"blank name", "register", `{"name":" ","password":"uma senha longa <3","role":"aluno"}`, 400, "invalid_name"},
		{"password short", "register", `{"name":"Ana","password":"1234567","role":"aluno"}`, 400, "invalid_password"},
		{"role invalid", "register", `{"name":"Ana","password":"uma senha longa <3","role":"admin"}`, 400, "invalid_role"},
		{"utf8", "register", "{\"name\":\"\xff\"}", 400, "invalid_json"},
		{"size", "register", `{"name":"` + strings.Repeat("a", 4096) + `"}`, 413, "request_too_large"},
		{"login role rejected", "login", `{"name":"Ana","password":"uma senha longa <3","role":"professor"}`, 400, "invalid_json"},
		{"login null password", "login", `{"name":"Ana","password":null}`, 400, "missing_credentials"},
	} {
		t.Run(value.name, func(t *testing.T) {
			mux, _, _ := newIdentityHandler(t, IdentityOptions{})
			w := identityRequest(t, mux, "POST", "/api/auth/"+value.path, value.body, nil, nil)
			if w.Code != value.status || !strings.Contains(w.Body.String(), value.code) {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	mux, _, _ := newIdentityHandler(t, IdentityOptions{})
	for _, path := range []string{"register", "login", "logout", "session"} {
		w := identityRequest(t, mux, "DELETE", "/api/auth/"+path, "", nil, nil)
		if w.Code != 405 || w.Header().Get("Allow") == "" {
			t.Fatal(path, w.Code)
		}
	}
	w := identityRequest(t, mux, "POST", "/api/auth/login", `{}`, nil, map[string]string{"Content-Type": "text/plain"})
	if w.Code != 415 {
		t.Fatal(w.Code)
	}
	w = identityRequest(t, mux, "POST", "/api/auth/logout", `{}`, nil, nil)
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
	for _, cookie := range []*http.Cookie{nil, {Name: SessionCookieName, Value: "bad"}} {
		w = identityRequest(t, mux, "GET", "/api/auth/session", "", cookie, nil)
		if w.Code != 401 || !strings.Contains(w.Body.String(), "invalid_session") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	// Identity cannot be selected using a user ID, role, or a room bearer token.
	w = identityRequest(t, mux, "GET", "/api/auth/session?userId=other", "", nil, map[string]string{"X-User-ID": "other", "Authorization": "Bearer room-resume-token"})
	if w.Code != 401 {
		t.Fatal("identity spoof accepted")
	}
}

func TestIdentityOriginProtectionAndSecureCookies(t *testing.T) {
	for _, value := range []struct {
		origin, fetch string
		want          int
	}{
		{"http://example.com", "same-origin", 401}, {"", "", 401},
		{"http://attacker.test", "cross-site", 403}, {"http://other.example.com", "same-site", 403},
		{"null", "", 403}, {"https://example.com", "", 403},
		{"http://example.com@attacker.test", "", 403}, {"http://example.com?bad=1", "", 403},
		{"", "cross-site", 403},
	} {
		mux, _, _ := newIdentityHandler(t, IdentityOptions{})
		headers := map[string]string{"Sec-Fetch-Site": value.fetch}
		if value.origin != "" {
			headers["Origin"] = value.origin
		}
		w := identityRequest(t, mux, "GET", "/api/auth/session", "", nil, headers)
		if w.Code != value.want {
			t.Fatal(value.origin, value.fetch, w.Code, w.Body.String())
		}
	}
	for _, target := range []string{"http://example.com", "https://example.com"} {
		mux, _, service := newIdentityHandler(t, IdentityOptions{SecureCookies: true})
		if _, err := service.Register(t.Context(), "Ana", accessPassword, identity.RoleStudent); err != nil {
			t.Fatal(err)
		}
		w := identityRequest(t, mux, "POST", target+"/api/auth/login", `{"name":"Ana","password":"uma senha longa <3"}`, nil, map[string]string{"Origin": "https://example.com"})
		if w.Code != 200 || len(w.Result().Cookies()) != 1 || !w.Result().Cookies()[0].Secure {
			t.Fatal("HTTPS cookie not protected", w.Code)
		}
	}
	// Origin enforcement covers logout as well as login and registration.
	mux, _, _ := newIdentityHandler(t, IdentityOptions{})
	for _, path := range []string{"register", "login", "logout"} {
		w := identityRequest(t, mux, "POST", "/api/auth/"+path, "", nil, map[string]string{"Origin": "https://attacker.test"})
		if w.Code != 403 {
			t.Fatal(path, w.Code)
		}
	}
}

func TestIdentityDuplicateNameRateLimitAndStorageFailure(t *testing.T) {
	mux, db, service := newIdentityHandler(t, IdentityOptions{})
	if _, err := service.Register(t.Context(), "Ana", accessPassword, identity.RoleStudent); err != nil {
		t.Fatal(err)
	}
	w := identityRequest(t, mux, "POST", "/api/auth/register", `{"name":" ana ","password":"uma senha longa <3","role":"professor"}`, nil, nil)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "name_unavailable") {
		t.Fatal(w.Code, w.Body.String())
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	w = identityRequest(t, mux, "POST", "/api/auth/login", `{"name":"Ana","password":"uma senha longa <3"}`, nil, nil)
	if w.Code != 500 || strings.Contains(w.Body.String(), "sql") || strings.Contains(w.Body.String(), "closed") || strings.Contains(w.Body.String(), "accounts.db") {
		t.Fatal("storage error exposed", w.Code, w.Body.String())
	}
	if len(w.Result().Cookies()) != 0 {
		t.Fatal("failed storage emitted a session cookie")
	}

	mux, _, _ = newIdentityHandler(t, IdentityOptions{})
	for i := 0; i < 11; i++ {
		w = identityRequest(t, mux, "POST", "/api/auth/login", `{"name":"Ana","password":"short"}`, nil, nil)
		if i < 10 && w.Code != 401 || i == 10 && (w.Code != 429 || w.Header().Get("Retry-After") == "") {
			t.Fatal("credential admission limit", i, w.Code)
		}
	}
	w = identityRequest(t, mux, "GET", "/api/auth/session", "", nil, nil)
	if w.Code != 401 {
		t.Fatal("login limit affected session lookup", w.Code)
	}
}

func TestIdentityRejectsAmbiguousCookiesAndExpiredSessionsWithoutMutatingCookies(t *testing.T) {
	mux, db, service := newIdentityHandler(t, IdentityOptions{})
	if _, err := service.Register(t.Context(), "Ana", accessPassword, identity.RoleStudent); err != nil {
		t.Fatal(err)
	}
	_, token, err := service.Login(t.Context(), "Ana", accessPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/api/auth/session", nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "other"})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("ambiguous cookies accepted", w.Code)
	}
	if _, err := db.SQL().Exec("UPDATE user_sessions SET created_at = ?, expires_at = ?", time.Now().Add(-2*time.Hour).Unix(), time.Now().Add(-time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	w = identityRequest(t, mux, "GET", "/api/auth/session", "", &http.Cookie{Name: SessionCookieName, Value: token}, nil)
	if w.Code != 401 || len(w.Result().Cookies()) != 0 {
		t.Fatal("expired session accepted or a delayed lookup could overwrite a new login", w.Code)
	}
}

func TestIdentityFailedSessionWritePreservesPreviousLogin(t *testing.T) {
	mux, db, service := newIdentityHandler(t, IdentityOptions{})
	if _, err := service.Register(t.Context(), "Ana", accessPassword, identity.RoleStudent); err != nil {
		t.Fatal(err)
	}
	_, token, err := service.Login(t.Context(), "Ana", accessPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SQL().Exec(`CREATE TRIGGER reject_session BEFORE INSERT ON user_sessions
		BEGIN SELECT RAISE(ABORT, 'storage unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: SessionCookieName, Value: token}
	w := identityRequest(t, mux, "POST", "/api/auth/login", `{"name":"Ana","password":"uma senha longa <3"}`, cookie, nil)
	if w.Code != 500 || len(w.Result().Cookies()) != 0 || strings.Contains(w.Body.String(), "storage unavailable") {
		t.Fatal("failed write emitted credential or storage details", w.Code, w.Body.String())
	}
	w = identityRequest(t, mux, "GET", "/api/auth/session", "", cookie, nil)
	if w.Code != 200 {
		t.Fatal("failed login revoked the previous session", w.Code, w.Body.String())
	}
}
