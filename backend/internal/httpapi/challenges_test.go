package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/database"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/httpapi"
	"github.com/ppp16bit/descompila/backend/internal/programs"
)

type savedChallenge struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Difficulty    string `json:"difficulty"`
	Description   string `json:"description"`
	InitialSource string `json:"initialSource"`
	Status        string `json:"status"`
	TestCases     []struct {
		Inputs         []string `json:"inputs"`
		ExpectedOutput string   `json:"expectedOutput"`
	} `json:"testCases"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func newChallengesHandler(t *testing.T) (http.Handler, *challenges.SQLiteStore) {
	t.Helper()
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "caminho.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	catalog := challenges.NewSQLite(db)
	return httpapi.NewHandler(programs.NewSQLite(db), catalog), catalog
}

func createHTTPChallenge(t *testing.T, catalog *challenges.SQLiteStore, title string) challenges.Challenge {
	t.Helper()
	challenge, err := catalog.Create(t.Context(), challenges.Values{
		Title: title, Description: "  descrição\n世界  ", InitialSource: "var resposta = ",
		TestCases: []challenges.TestCase{
			{Inputs: []string{"", "  á\nβ  "}, ExpectedOutput: "resultado \n"},
			{Inputs: []string{}, ExpectedOutput: ""},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return challenge
}

func decodeChallenge(t *testing.T, response *httptest.ResponseRecorder) savedChallenge {
	t.Helper()
	var challenge savedChallenge
	if err := json.Unmarshal(response.Body.Bytes(), &challenge); err != nil {
		t.Fatalf("decode: %v body=%s", err, response.Body.String())
	}
	return challenge
}

func TestChallengeDetailPreservesPublishedCases(t *testing.T) {
	handler, catalog := newChallengesHandler(t)
	created := createHTTPChallenge(t, catalog, "Soma")
	response := serve(t, handler, http.MethodGet, "/api/challenges/"+created.ID, "")
	got := decodeChallenge(t, response)
	if response.Code != http.StatusOK || got.ID != created.ID || got.Title != "Soma" ||
		got.Description != created.Description || got.InitialSource != created.InitialSource ||
		got.Status != "active" || got.Difficulty != "easy" || len(got.TestCases) != 2 ||
		!reflect.DeepEqual(got.TestCases[0].Inputs, created.TestCases[0].Inputs) ||
		got.TestCases[0].ExpectedOutput != "resultado \n" || got.TestCases[1].Inputs == nil ||
		len(got.TestCases[1].Inputs) != 0 || got.TestCases[1].ExpectedOutput != "" {
		t.Fatalf("status=%d desafio=%+v", response.Code, got)
	}
	if _, err := time.Parse(time.RFC3339Nano, got.CreatedAt); err != nil {
		t.Fatal(err)
	}
}

func TestChallengesHTTPListFiltersAndPagination(t *testing.T) {
	handler, catalog := newChallengesHandler(t)
	ids := make([]string, 0, 3)
	for _, title := range []string{"A", "B", "C"} {
		created := createHTTPChallenge(t, catalog, title)
		ids = append(ids, created.ID)
	}
	if _, err := catalog.SetStatus(t.Context(), ids[1], challenges.StatusArchived); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		target string
		count  int
		status string
	}{{"/api/challenges", 2, "active"}, {"/api/challenges?status=archived", 1, "archived"}, {"/api/challenges?status=all&limit=2&offset=1", 2, ""}} {
		response := serve(t, handler, http.MethodGet, test.target, "")
		var list struct {
			Items  []map[string]any `json:"items"`
			Limit  int              `json:"limit"`
			Offset int              `json:"offset"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || response.Code != 200 || len(list.Items) != test.count || list.Items == nil {
			t.Fatalf("target=%s status=%d list=%+v err=%v", test.target, response.Code, list, err)
		}
		for _, item := range list.Items {
			if test.status != "" && item["status"] != test.status {
				t.Fatalf("unexpected item: %v", item)
			}
			if item["testCaseCount"] != float64(2) || item["difficulty"] != "easy" || item["description"] != nil || item["initialSource"] != nil || item["testCases"] != nil {
				t.Fatalf("summary shape=%v", item)
			}
		}
	}
	for _, target := range []string{"/api/challenges?limit=0", "/api/challenges?offset=-1", "/api/challenges?status=deleted", "/api/challenges?status=active&status=all", "/api/challenges?extra=1"} {
		if response := serve(t, handler, http.MethodGet, target, ""); response.Code != 400 {
			t.Fatalf("target=%s status=%d body=%s", target, response.Code, response.Body.String())
		}
	}
}

func TestChallengeEvaluationHTTPValidationAndLimits(t *testing.T) {
	handler, catalog := newChallengesHandler(t)
	challenge := createHTTPChallenge(t, catalog, "Soma")
	target := "/api/challenges/" + challenge.ID + "/evaluate"
	cases := []struct {
		name, body, code string
		status           int
	}{
		{"invalid json", `{`, "invalid_json", 400},
		{"multiple", `{"source":""}{}`, "invalid_json", 400},
		{"unknown", `{"source":"","testCases":[]}`, "invalid_json", 400},
		{"source missing", `{}`, "missing_source", 400},
		{"source large", `{"source":"` + strings.Repeat("x", execution.MaxSourceBytes+1) + `"}`, "source_too_large", 413},
		{"cases null", `{"source":"","customCases":null}`, "invalid_test_cases", 400},
		{"case unknown", `{"source":"","customCases":[{"inputs":[],"expectedOutput":"","extra":1}]}`, "invalid_test_cases", 400},
		{"inputs missing", `{"source":"","customCases":[{"expectedOutput":""}]}`, "invalid_test_case", 400},
		{"inputs null", `{"source":"","customCases":[{"inputs":null,"expectedOutput":""}]}`, "invalid_inputs", 400},
		{"output missing", `{"source":"","customCases":[{"inputs":[]}]}`, "invalid_test_case", 400},
		{"output large", `{"source":"","customCases":[{"inputs":[],"expectedOutput":"` + strings.Repeat("x", 65537) + `"}]}`, "expected_output_too_large", 413},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			response := serve(t, handler, http.MethodPost, target, test.body)
			var apiError rawError
			if err := json.Unmarshal(response.Body.Bytes(), &apiError); err != nil || response.Code != test.status || apiError.Code != test.code {
				t.Fatalf("status=%d erro=%+v body=%s", response.Code, apiError, response.Body.String())
			}
		})
	}

	tooMany := make([]map[string]any, 21)
	for index := range tooMany {
		tooMany[index] = map[string]any{"inputs": []string{}, "expectedOutput": ""}
	}
	largeInput := strings.Repeat("x", execution.MaxInputBytes+1)
	tooManyInputs := make([]string, execution.MaxInputs+1)
	totalInputs := make([]string, execution.MaxTotalInputBytes/execution.MaxInputBytes+1)
	for index := range totalInputs {
		totalInputs[index] = strings.Repeat("x", execution.MaxInputBytes)
	}
	for name, test := range map[string]struct {
		testCases any
		status    int
		code      string
	}{
		"too many cases":   {tooMany, 400, "invalid_test_cases"},
		"input too large":  {[]map[string]any{{"inputs": []string{largeInput}, "expectedOutput": ""}}, 413, "input_too_large"},
		"too many inputs":  {[]map[string]any{{"inputs": tooManyInputs, "expectedOutput": ""}}, 413, "too_many_inputs"},
		"inputs too large": {[]map[string]any{{"inputs": totalInputs, "expectedOutput": ""}}, 413, "inputs_too_large"},
	} {
		t.Run(name, func(t *testing.T) {
			body, _ := json.Marshal(map[string]any{"source": "", "customCases": test.testCases})
			response := serve(t, handler, http.MethodPost, target, string(body))
			var apiError rawError
			_ = json.Unmarshal(response.Body.Bytes(), &apiError)
			if response.Code != test.status || apiError.Code != test.code {
				t.Fatalf("status=%d error=%+v", response.Code, apiError)
			}
		})
	}
	largeBody := `{"source":"","customCases":[{"inputs":[],"expectedOutput":"` + strings.Repeat("x", httpapi.MaxChallengeRequestBytes) + `"}]}`
	if response := serve(t, handler, http.MethodPost, target, largeBody); response.Code != 413 {
		t.Fatalf("body limit status=%d", response.Code)
	}
	invalidUTF8 := append([]byte(`{"source":"`), 0xff)
	invalidUTF8 = append(invalidUTF8, []byte(`"}`)...)
	utf8Request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(string(invalidUTF8)))
	utf8Request.Header.Set("Content-Type", "application/json")
	utf8Response := httptest.NewRecorder()
	handler.ServeHTTP(utf8Response, utf8Request)
	if utf8Response.Code != 400 || !strings.Contains(utf8Response.Body.String(), "invalid_json") {
		t.Fatalf("invalid UTF-8 status=%d body=%s", utf8Response.Code, utf8Response.Body.String())
	}
	request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(`{"source":""}`))
	request.Header.Set("Content-Type", "text/plain")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 415 {
		t.Fatalf("media status=%d", response.Code)
	}
}

type failingChallengeStore struct{}

var challengePrivateError = errors.New("SQL /private/challenges.db secret")

func (failingChallengeStore) Get(context.Context, string) (challenges.Challenge, error) {
	return challenges.Challenge{}, challengePrivateError
}
func (failingChallengeStore) List(context.Context, challenges.Status, int, int) (challenges.Page, error) {
	return challenges.Page{}, challengePrivateError
}
func TestChallengeStoreFailuresAreRedacted(t *testing.T) {
	handler := httpapi.NewHandler(nil, failingChallengeStore{})
	for _, target := range []string{"/api/challenges", "/api/challenges/id"} {
		response := serve(t, handler, http.MethodGet, target, "")
		if response.Code != 500 || strings.Contains(response.Body.String(), "SQL") || strings.Contains(response.Body.String(), "/private") {
			t.Fatalf("GET %s status=%d body=%s", target, response.Code, response.Body.String())
		}
	}
}

func TestChallengeMissingAndMethods(t *testing.T) {
	handler, _ := newChallengesHandler(t)
	response := serve(t, handler, http.MethodGet, "/api/challenges/missing", "")
	var apiError rawError
	_ = json.Unmarshal(response.Body.Bytes(), &apiError)
	if response.Code != 404 || apiError.Code != "challenge_not_found" {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	for _, test := range []struct{ method, path string }{
		{"POST", "/api/challenges"}, {"PUT", "/api/challenges"}, {"PUT", "/api/challenges/id"}, {"DELETE", "/api/challenges/id"},
	} {
		if response := serve(t, handler, test.method, test.path, ""); response.Code != 405 || response.Header().Get("Allow") != "GET" {
			t.Fatalf("%s %s status=%d", test.method, test.path, response.Code)
		}
	}
}
