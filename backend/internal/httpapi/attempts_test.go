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

	"github.com/ppp16bit/tcc-project/backend/internal/attempts"
	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
	"github.com/ppp16bit/tcc-project/backend/internal/database"
	"github.com/ppp16bit/tcc-project/backend/internal/httpapi"
	"github.com/ppp16bit/tcc-project/backend/internal/programs"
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
		Status          string `json:"status"`
		Output          string `json:"output"`
		InputsConsumed  int    `json:"inputsConsumed"`
		InputsRemaining int    `json:"inputsRemaining"`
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

func newAttemptsHandler(t *testing.T, path string) (http.Handler, *database.SQLite, *challenges.SQLiteStore) {
	t.Helper()
	db, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	challengeStore := challenges.NewSQLite(db)
	handler := httpapi.NewHandlerWithAttempts(programs.NewSQLite(db), challengeStore, attempts.NewSQLite(db))
	return handler, db, challengeStore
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

func TestAttemptsHTTPRealFlowAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caminho.db")
	handler, db, challengeStore := newAttemptsHandler(t, path)
	server := httptest.NewServer(handler)
	challenge := createEvaluationChallenge(t, challengeStore)
	source := "var valor: numero\nleia valor\nexiba valor * 2"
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

	wrongResponse := serve(t, restartedHandler, http.MethodPost, "/api/challenges/"+challenge.ID+"/attempts", `{"source":"exiba 0"}`)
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
	created attempts.Attempt
}

func (s *failingAttemptStore) Create(_ context.Context, snapshot challenges.Challenge, source string, _ ...attempts.Author) (attempts.Attempt, error) {
	s.created = attempts.Attempt{ID: "kept-id", ChallengeID: snapshot.ID, Source: source, Snapshot: snapshot, State: attempts.StateRunning, TotalCount: len(snapshot.TestCases)}
	return s.created, nil
}
func (*failingAttemptStore) SaveProgress(context.Context, string, []attempts.CaseResult, int) error {
	return errors.New("SQL /private/path secret")
}
func (*failingAttemptStore) Complete(context.Context, string, attempts.Completion) (attempts.Attempt, error) {
	return attempts.Attempt{}, errors.New("SQL /private/path secret")
}
func (s *failingAttemptStore) Get(_ context.Context, id string) (attempts.Attempt, error) {
	if s.created.ID == id {
		return s.created, nil
	}
	return attempts.Attempt{}, attempts.ErrNotFound
}
func (*failingAttemptStore) List(context.Context, string, int, int) ([]attempts.Summary, error) {
	return nil, errors.New("unused")
}
func (*failingAttemptStore) InterruptRunning(context.Context, string) (int, error) { return 0, nil }
func (*failingAttemptStore) PutReview(context.Context, string, attempts.ReviewValues) (attempts.Review, bool, error) {
	return attempts.Review{}, false, errors.New("SQL /private/path secret")
}
func (*failingAttemptStore) GetReview(context.Context, string) (attempts.Review, error) {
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
	store := &failingAttemptStore{}
	handler := httpapi.NewHandlerWithAttempts(programs.NewSQLite(db), challengeStore, store)
	response := serve(t, handler, http.MethodPost, "/api/challenges/"+challenge.ID+"/attempts", `{"source":"exiba 0"}`)
	if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), `"attemptId":"kept-id"`) || strings.Contains(response.Body.String(), "SQL") || strings.Contains(response.Body.String(), "/private") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
