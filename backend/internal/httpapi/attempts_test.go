package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/database"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/httpapi"
	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/ppp16bit/descompila/backend/internal/programs"
)

type savedAttempt struct {
	ID          string `json:"id"`
	ChallengeID string `json:"challengeId"`
	Source      string `json:"source"`
	State       string `json:"state"`
	Snapshot    struct {
		Title     string `json:"title"`
		TestCases []struct {
			Inputs         []string `json:"inputs"`
			ExpectedOutput string   `json:"expectedOutput"`
		} `json:"testCases"`
	} `json:"snapshot"`
	Results []struct {
		Status     string `json:"status"`
		Output     string `json:"output"`
		LogicHints []struct {
			Code    string `json:"code"`
			Line    int    `json:"line"`
			Message string `json:"message"`
		} `json:"logicHints"`
		FirstDifference *struct {
			Line     int    `json:"line"`
			Kind     string `json:"kind"`
			Expected string `json:"expected"`
			Received string `json:"received"`
		} `json:"firstDifference"`
		InputsConsumed  int `json:"inputsConsumed"`
		InputsRemaining int `json:"inputsRemaining"`
		Error           *struct {
			Code string `json:"code"`
		} `json:"error"`
	} `json:"results"`
	PassedCount int          `json:"passedCount"`
	TotalCount  int          `json:"totalCount"`
	Review      *savedReview `json:"review"`
}

type savedReview struct {
	AttemptID    string `json:"attemptId"`
	ReviewerName string `json:"reviewerName"`
	Comment      string `json:"comment"`
	Verdict      string `json:"verdict"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

func TestHiddenChallengeCasesStayOnTheServer(t *testing.T) {
	handler, db, catalog := newAttemptsHandler(t, filepath.Join(t.TempDir(), "hidden.db"))
	defer db.Close()
	_, session := attemptTestSession(t, db)
	handler = withAttemptSession(handler, session)
	challenge, err := catalog.Create(t.Context(), challenges.Values{Title: "Eco", TestCases: []challenges.TestCase{
		{Inputs: []string{"amostra"}, ExpectedOutput: "amostra\n"},
		{Inputs: []string{"entrada-reservada"}, ExpectedOutput: "resposta-reservada\n", Hidden: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	const request = `{"source":"var palavra: texto\nleia palavra\nescreva palavra"}`
	path := "/api/challenges/" + challenge.ID
	public := serve(t, handler, http.MethodGet, path, "")
	if public.Code != 200 || len(decodeChallenge(t, public).TestCases) != 1 || strings.Contains(public.Body.String(), "-reservada") {
		t.Fatalf("public challenge reveals hidden data: %s", public.Body.String())
	}
	preview := serve(t, handler, http.MethodPost, path+"/evaluate", request)
	published := decodeAttempt(t, preview.Body.String())
	if preview.Code != 200 || published.PassedCount != 1 || published.TotalCount != 1 || len(published.Results) != 1 {
		t.Fatalf("preview should evaluate only the public example: %s", preview.Body.String())
	}
	response := serve(t, handler, http.MethodPost, path+"/attempts", request)
	submitted := decodeAttempt(t, response.Body.String())
	if response.Code != 201 || submitted.PassedCount != 1 || submitted.TotalCount != 2 {
		t.Fatalf("submission did not evaluate the hidden test: %s", response.Body.String())
	}
	history := serve(t, handler, http.MethodGet, "/api/attempts/"+submitted.ID, "")
	if history.Code != 200 {
		t.Fatalf("saved attempt: %s", history.Body.String())
	}
	for _, body := range []string{preview.Body.String(), response.Body.String(), history.Body.String()} {
		attempt := decodeAttempt(t, body)
		if len(attempt.Snapshot.TestCases) != 1 || len(attempt.Results) != 1 || strings.Contains(body, "-reservada") {
			t.Fatalf("hidden test inputs, outputs or differences were exposed: %s", body)
		}
	}
}

func newAttemptsHandler(t *testing.T, path string) (http.Handler, *database.SQLite, *challenges.SQLiteStore) {
	t.Helper()
	db, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	challengeStore := challenges.NewSQLite(db)
	handler := attemptHandlerWithIdentity(db, challengeStore, attempts.NewSQLite(db))
	return handler, db, challengeStore
}

func attemptHandlerWithIdentity(db *database.SQLite, catalog challenges.Store, store attempts.Store) http.Handler {
	accounts := identity.NewService(identity.NewSQLite(db))
	return httpapi.NewHandlerWithIdentity(programs.NewSQLite(db), catalog, store, accounts, httpapi.IdentityOptions{}, execution.NewBudget(execution.MaxConcurrentRuns))
}

func attemptTestSession(t *testing.T, db *database.SQLite) (identity.User, *http.Cookie) {
	t.Helper()
	service := identity.NewService(identity.NewSQLite(db))
	const password = "senha de teste do Caminho"
	account, err := service.Register(t.Context(), "Ana", password, identity.RoleStudent)
	if err != nil {
		t.Fatal(err)
	}
	_, token, err := service.Login(t.Context(), account.Name, password, "")
	if err != nil {
		t.Fatal(err)
	}
	return account, &http.Cookie{Name: httpapi.SessionCookieName, Value: token}
}

func withAttemptSession(handler http.Handler, cookie *http.Cookie) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(cookie)
		handler.ServeHTTP(w, r)
	})
}

func createEvaluationChallenge(t *testing.T, store *challenges.SQLiteStore) challenges.Challenge {
	t.Helper()
	challenge, err := store.Create(t.Context(), challenges.Values{Title: "Dobro", Description: "Mostre o dobro.", InitialSource: "",
		TestCases: []challenges.TestCase{{Inputs: []string{"5"}, ExpectedOutput: "10\n"}, {Inputs: []string{"8"}, ExpectedOutput: "16\n"}}})
	if err != nil {
		t.Fatal(err)
	}
	return challenge
}

func decodeAttempt(t *testing.T, body string) savedAttempt {
	t.Helper()
	var result savedAttempt
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatalf("decode attempt: %v body=%s", err, body)
	}
	return result
}

func TestTestSolutionUsesOfficialEvaluatorWithoutCreatingAttempt(t *testing.T) {
	handler, db, store := newAttemptsHandler(t, filepath.Join(t.TempDir(), "caminho.db"))
	defer db.Close()
	challenge := createEvaluationChallenge(t, store)
	base := "/api/challenges/" + challenge.ID
	source := "var valor: numero\nleia valor\nescreva valor * 2"
	payload := map[string]any{"source": source, "customCases": []map[string]any{
		{"inputs": []string{"8"}, "expectedOutput": "16"},
	}}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	w := serve(t, handler, http.MethodPost, base+"/evaluate", string(encoded))
	if w.Code != http.StatusOK || w.Header().Get("Location") != "" {
		t.Fatalf("preview status=%d body=%s", w.Code, w.Body.String())
	}
	preview := decodeAttempt(t, w.Body.String())
	if preview.ID != "" || preview.ChallengeID != challenge.ID || preview.Source != source ||
		preview.State != "completed" || preview.PassedCount != 2 || preview.TotalCount != 3 ||
		len(preview.Snapshot.TestCases) != 2 || len(preview.Results) != 3 ||
		preview.Results[2].Status != "wrong_output" || preview.Results[2].Output != "16\n" {
		t.Fatalf("preview=%+v", preview)
	}
	if difference := preview.Results[2].FirstDifference; difference == nil || difference.Line != 1 ||
		difference.Kind != "line_break" || difference.Expected != "16" || difference.Received != "16" {
		t.Fatalf("preview first difference=%+v", difference)
	}
	saved, err := attempts.NewSQLite(db).List(t.Context(), challenge.ID, 20, 0)
	if err != nil || len(saved) != 0 {
		t.Fatalf("preview wrote a submission: %v %v", saved, err)
	}
	w = serve(t, handler, http.MethodPost, base+"/attempts", string(encoded))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("submission accepted client-supplied cases: %d %s", w.Code, w.Body.String())
	}
	encoded, _ = json.Marshal(map[string]string{"source": source})
	w = serve(t, handler, http.MethodPost, base+"/attempts", string(encoded))
	if w.Code != http.StatusCreated {
		t.Fatalf("submission status=%d body=%s", w.Code, w.Body.String())
	}
	attempt := decodeAttempt(t, w.Body.String())
	if attempt.ID == "" || attempt.PassedCount != preview.PassedCount || !reflect.DeepEqual(attempt.Results, preview.Results[:2]) {
		t.Fatalf("submission differs from official preview cases: %+v %+v", attempt, preview)
	}
}

func TestChallengeLogicHintIsReturnedAndPersisted(t *testing.T) {
	handler, db, store := newAttemptsHandler(t, filepath.Join(t.TempDir(), "caminho.db"))
	defer db.Close()
	challenge := createEvaluationChallenge(t, store)
	base := "/api/challenges/" + challenge.ID
	source := "var valor: numero\nleia valor\nse valor > 10:\n    escreva valor * 2\nsenao:\n    escreva 0"
	encoded, err := json.Marshal(map[string]string{"source": source})
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"evaluate", "attempts"} {
		response := serve(t, handler, http.MethodPost, base+"/"+route, string(encoded))
		if response.Code != http.StatusOK && response.Code != http.StatusCreated {
			t.Fatalf("%s: status=%d body=%s", route, response.Code, response.Body.String())
		}
		result := decodeAttempt(t, response.Body.String())
		if len(result.Results) != 2 || result.Results[0].Status != "wrong_output" ||
			len(result.Results[0].LogicHints) != 1 || result.Results[0].LogicHints[0].Code != "same_decision_outcome" ||
			result.Results[0].LogicHints[0].Line != 3 {
			t.Fatalf("%s: missing logic hint: %+v", route, result.Results)
		}
		if route == "attempts" {
			stored, err := attempts.NewSQLite(db).Get(t.Context(), result.ID)
			if err != nil || len(stored.Results[0].LogicHints) != 1 {
				t.Fatalf("logic hint was not persisted: %+v err=%v", stored.Results, err)
			}
		}
	}
}

func TestAttemptsHTTPRealFlowAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caminho.db")
	handler, db, challengeStore := newAttemptsHandler(t, path)
	_, cookie := attemptTestSession(t, db)
	server := httptest.NewServer(withAttemptSession(handler, cookie))
	challenge := createEvaluationChallenge(t, challengeStore)
	source := "var valor: numero\nleia valor\nescreva valor * 2"
	body, _ := json.Marshal(map[string]string{"source": source})
	response, err := http.Post(server.URL+"/api/challenges/"+challenge.ID+"/attempts", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	created := decodeAttempt(t, string(encoded))
	if response.StatusCode != http.StatusCreated || created.ID == "" || response.Header.Get("Location") != "/api/attempts/"+created.ID || created.State != "completed" || created.PassedCount != 2 || created.TotalCount != 2 {
		t.Fatalf("status=%d location=%q attempt=%+v body=%s", response.StatusCode, response.Header.Get("Location"), created, encoded)
	}
	for index, result := range created.Results {
		if result.Status != "passed" || result.InputsConsumed != 1 || result.InputsRemaining != 0 {
			t.Fatalf("result[%d]=%+v", index, result)
		}
	}
	server.Close()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	restartedHandler, restartedDB, restartedChallenges := newAttemptsHandler(t, path)
	defer restartedDB.Close()
	restartedHandler = withAttemptSession(restartedHandler, cookie)
	restarted := httptest.NewServer(restartedHandler)
	defer restarted.Close()
	get, err := http.Get(restarted.URL + "/api/attempts/" + created.ID)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ = io.ReadAll(get.Body)
	get.Body.Close()
	persisted := decodeAttempt(t, string(encoded))
	if get.StatusCode != http.StatusOK || !reflect.DeepEqual(persisted, created) {
		t.Fatalf("status=%d persisted=%+v created=%+v", get.StatusCode, persisted, created)
	}

	updated := challenges.Values{Title: "Alterado", Description: "Outro", InitialSource: "", TestCases: []challenges.TestCase{{ExpectedOutput: "novo\n"}}}
	if _, err := restartedChallenges.Update(t.Context(), challenge.ID, updated); err != nil {
		t.Fatal(err)
	}
	get, err = http.Get(restarted.URL + "/api/attempts/" + created.ID)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ = io.ReadAll(get.Body)
	get.Body.Close()
	persisted = decodeAttempt(t, string(encoded))
	if persisted.Snapshot.Title != "Dobro" || len(persisted.Snapshot.TestCases) != 2 {
		t.Fatalf("snapshot changed=%+v", persisted.Snapshot)
	}

	wrongResponse := serve(t, restartedHandler, http.MethodPost, "/api/challenges/"+challenge.ID+"/attempts", `{"source":"escreva 0"}`)
	wrong := decodeAttempt(t, wrongResponse.Body.String())
	if wrongResponse.Code != http.StatusCreated || wrong.PassedCount != 0 || len(wrong.Results) != 1 || wrong.Results[0].Status != "wrong_output" {
		t.Fatalf("status=%d wrong=%+v", wrongResponse.Code, wrong)
	}
	list := serve(t, restartedHandler, http.MethodGet, "/api/challenges/"+challenge.ID+"/attempts", "")
	var summaries struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &summaries); err != nil || list.Code != http.StatusOK || len(summaries.Items) != 2 {
		t.Fatalf("status=%d list=%s err=%v", list.Code, list.Body.String(), err)
	}
	for _, item := range summaries.Items {
		if item["source"] != nil || item["snapshot"] != nil || item["results"] != nil {
			t.Fatalf("summary leaked details: %v", item)
		}
	}
	page := serve(t, restartedHandler, http.MethodGet, "/api/challenges/"+challenge.ID+"/attempts?limit=1&offset=1", "")
	if err := json.Unmarshal(page.Body.Bytes(), &summaries); err != nil || page.Code != http.StatusOK || len(summaries.Items) != 1 {
		t.Fatalf("page status=%d body=%s err=%v", page.Code, page.Body.String(), err)
	}
	if invalid := serve(t, restartedHandler, http.MethodGet, "/api/challenges/"+challenge.ID+"/attempts?limit=0", ""); invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid pagination status=%d body=%s", invalid.Code, invalid.Body.String())
	}
}

func TestAttemptsHTTPArchivedMissingAndValidation(t *testing.T) {
	handler, db, challengeStore := newAttemptsHandler(t, filepath.Join(t.TempDir(), "caminho.db"))
	defer db.Close()
	_, cookie := attemptTestSession(t, db)
	handler = withAttemptSession(handler, cookie)
	challenge := createEvaluationChallenge(t, challengeStore)
	if _, err := challengeStore.SetStatus(t.Context(), challenge.ID, challenges.StatusArchived); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		method, target, body string
		status               int
		code                 string
	}{
		{http.MethodPost, "/api/challenges/" + challenge.ID + "/attempts", `{"source":""}`, 409, "challenge_archived"},
		{http.MethodPost, "/api/challenges/missing/attempts", `{"source":""}`, 404, "challenge_not_found"},
		{http.MethodGet, "/api/attempts/missing", "", 404, "attempt_not_found"},
		{http.MethodPost, "/api/challenges/" + challenge.ID + "/attempts", `{}`, 400, "missing_source"},
		{http.MethodPost, "/api/challenges/" + challenge.ID + "/attempts", `{"source":"","extra":1}`, 400, "invalid_json"},
	} {
		response := serve(t, handler, test.method, test.target, test.body)
		var failure map[string]any
		_ = json.Unmarshal(response.Body.Bytes(), &failure)
		if response.Code != test.status || failure["code"] != test.code {
			t.Fatalf("target=%s status=%d body=%s", test.target, response.Code, response.Body.String())
		}
	}
}

type failingAttemptStore struct {
	challenge challenges.Challenge
	created   attempts.Attempt
}

func (s *failingAttemptStore) Create(_ context.Context, challengeID string, source string, _ ...attempts.Author) (attempts.Attempt, error) {
	snapshot := s.challenge
	if challengeID != snapshot.ID {
		return attempts.Attempt{}, challenges.ErrNotFound
	}
	s.created = attempts.Attempt{ID: "kept-id", ChallengeID: snapshot.ID, Source: source, Snapshot: snapshot, State: attempts.StateRunning, TotalCount: len(snapshot.TestCases)}
	return s.created, nil
}
func (*failingAttemptStore) SaveProgress(context.Context, string, []attempts.CaseResult, int) error {
	return errors.New("SQL /private/path secret")
}
func (*failingAttemptStore) Complete(context.Context, string, attempts.Completion) (attempts.Attempt, error) {
	return attempts.Attempt{}, errors.New("SQL /private/path secret")
}
func (s *failingAttemptStore) GetForAuthor(_ context.Context, id, _ string) (attempts.Attempt, error) {
	if s.created.ID == id {
		return s.created, nil
	}
	return attempts.Attempt{}, attempts.ErrNotFound
}
func (*failingAttemptStore) ListForAuthor(context.Context, string, string, int, int) ([]attempts.Summary, error) {
	return nil, errors.New("unused")
}
func (*failingAttemptStore) InterruptRunning(context.Context, string) (int, error) { return 0, nil }
func (*failingAttemptStore) PutReviewForAuthor(context.Context, string, attempts.ReviewValues) (attempts.Review, bool, error) {
	return attempts.Review{}, false, errors.New("SQL /private/path secret")
}
func (*failingAttemptStore) GetReviewForAuthor(context.Context, string, string) (attempts.Review, error) {
	return attempts.Review{}, errors.New("SQL /private/path secret")
}

func TestAttemptPersistenceFailureKeepsIDAndHidesInternalDetails(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "caminho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	challengeStore := challenges.NewSQLite(db)
	challenge := createEvaluationChallenge(t, challengeStore)
	store := &failingAttemptStore{challenge: challenge}
	handler := httpapi.NewHandlerWithAttempts(programs.NewSQLite(db), challengeStore, store)
	response := serve(t, handler, http.MethodPost, "/api/challenges/"+challenge.ID+"/attempts", `{"source":"escreva 0"}`)
	if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), `"attemptId":"kept-id"`) || strings.Contains(response.Body.String(), "SQL") || strings.Contains(response.Body.String(), "/private") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
