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

	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
	"github.com/ppp16bit/tcc-project/backend/internal/database"
	"github.com/ppp16bit/tcc-project/backend/internal/execution"
	"github.com/ppp16bit/tcc-project/backend/internal/httpapi"
	"github.com/ppp16bit/tcc-project/backend/internal/programs"
)

type savedChallenge struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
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

func newChallengesHandler(t *testing.T) http.Handler {
	t.Helper()
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "caminho.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return httpapi.NewHandler(programs.NewSQLite(db), challenges.NewSQLite(db))
}

func challengeBody(title string) string {
	body, _ := json.Marshal(map[string]any{
		"title": "  " + title + "  ", "description": "  descrição\n世界  ", "initialSource": "var resposta = ",
		"testCases": []map[string]any{
			{"inputs": []string{"", "  á\nβ  "}, "expectedOutput": "resultado \n"},
			{"inputs": []string{}, "expectedOutput": ""},
		},
	})
	return string(body)
}

func decodeChallenge(t *testing.T, response *httptest.ResponseRecorder) savedChallenge {
	t.Helper()
	var challenge savedChallenge
	if err := json.Unmarshal(response.Body.Bytes(), &challenge); err != nil {
		t.Fatalf("decode: %v body=%s", err, response.Body.String())
	}
	return challenge
}

func TestChallengesHTTPCRUDWithoutDeletion(t *testing.T) {
	handler := newChallengesHandler(t)
	createdResponse := serve(t, handler, http.MethodPost, "/api/challenges", challengeBody("Soma"))
	created := decodeChallenge(t, createdResponse)
	if createdResponse.Code != 201 || created.ID == "" || created.Title != "Soma" || created.Status != "active" || len(created.TestCases) != 2 || created.TestCases[0].Inputs[1] != "  á\nβ  " || created.TestCases[0].ExpectedOutput != "resultado \n" || createdResponse.Header().Get("Location") != "/api/challenges/"+created.ID {
		t.Fatalf("status=%d location=%q challenge=%+v", createdResponse.Code, createdResponse.Header().Get("Location"), created)
	}
	if _, err := time.Parse(time.RFC3339Nano, created.CreatedAt); err != nil {
		t.Fatal(err)
	}
	got := decodeChallenge(t, serve(t, handler, http.MethodGet, "/api/challenges/"+created.ID, ""))
	if !reflect.DeepEqual(got, created) {
		t.Fatalf("got=%+v created=%+v", got, created)
	}
	updatedResponse := serve(t, handler, http.MethodPut, "/api/challenges/"+created.ID, challengeBody("Editado"))
	updated := decodeChallenge(t, updatedResponse)
	if updatedResponse.Code != 200 || updated.ID != created.ID || updated.CreatedAt != created.CreatedAt || updated.Status != "active" || updated.Title != "Editado" {
		t.Fatalf("updated=%+v", updated)
	}
	archived := decodeChallenge(t, serve(t, handler, http.MethodPatch, "/api/challenges/"+created.ID+"/status", `{"status":"archived"}`))
	if archived.Status != "archived" {
		t.Fatalf("archived=%+v", archived)
	}
	repeated := decodeChallenge(t, serve(t, handler, http.MethodPatch, "/api/challenges/"+created.ID+"/status", `{"status":"archived"}`))
	if repeated.UpdatedAt != archived.UpdatedAt {
		t.Fatalf("same status changed timestamp: %s -> %s", archived.UpdatedAt, repeated.UpdatedAt)
	}
	editedArchived := decodeChallenge(t, serve(t, handler, http.MethodPut, "/api/challenges/"+created.ID, challengeBody("Arquivado editado")))
	if editedArchived.Status != "archived" {
		t.Fatalf("update reactivated challenge: %+v", editedArchived)
	}
	reactivated := decodeChallenge(t, serve(t, handler, http.MethodPatch, "/api/challenges/"+created.ID+"/status", `{"status":"active"}`))
	if reactivated.Status != "active" {
		t.Fatalf("reactivated=%+v", reactivated)
	}
}

func TestChallengesHTTPListFiltersAndPagination(t *testing.T) {
	handler := newChallengesHandler(t)
	ids := make([]string, 0, 3)
	for _, title := range []string{"A", "B", "C"} {
		created := decodeChallenge(t, serve(t, handler, http.MethodPost, "/api/challenges", challengeBody(title)))
		ids = append(ids, created.ID)
	}
	serve(t, handler, http.MethodPatch, "/api/challenges/"+ids[1]+"/status", `{"status":"archived"}`)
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
			if item["testCaseCount"] != float64(2) || item["description"] != nil || item["initialSource"] != nil || item["testCases"] != nil {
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

func TestChallengesHTTPValidationAndLimits(t *testing.T) {
	handler := newChallengesHandler(t)
	validCase := `[{"inputs":[],"expectedOutput":""}]`
	cases := []struct {
		name, body, code string
		status           int
	}{
		{"invalid json", `{`, "invalid_json", 400},
		{"multiple", challengeBody("X") + `{}`, "invalid_json", 400},
		{"unknown", `{"title":"T","description":"D","initialSource":"","testCases":` + validCase + `,"id":"x"}`, "invalid_json", 400},
		{"title missing", `{"description":"D","initialSource":"","testCases":` + validCase + `}`, "missing_title", 400},
		{"title null", `{"title":null,"description":"D","initialSource":"","testCases":` + validCase + `}`, "missing_title", 400},
		{"title empty", `{"title":"  ","description":"D","initialSource":"","testCases":` + validCase + `}`, "invalid_title", 400},
		{"title long", `{"title":"` + strings.Repeat("á", 101) + `","description":"D","initialSource":"","testCases":` + validCase + `}`, "invalid_title", 400},
		{"description missing", `{"title":"T","initialSource":"","testCases":` + validCase + `}`, "missing_description", 400},
		{"description blank", `{"title":"T","description":" \n ","initialSource":"","testCases":` + validCase + `}`, "invalid_description", 400},
		{"description large", `{"title":"T","description":"` + strings.Repeat("x", 16385) + `","initialSource":"","testCases":` + validCase + `}`, "description_too_large", 413},
		{"source missing", `{"title":"T","description":"D","testCases":` + validCase + `}`, "missing_initial_source", 400},
		{"source large", `{"title":"T","description":"D","initialSource":"` + strings.Repeat("x", execution.MaxSourceBytes+1) + `","testCases":` + validCase + `}`, "initial_source_too_large", 413},
		{"cases missing", `{"title":"T","description":"D","initialSource":""}`, "invalid_test_cases", 400},
		{"cases null", `{"title":"T","description":"D","initialSource":"","testCases":null}`, "invalid_test_cases", 400},
		{"cases empty", `{"title":"T","description":"D","initialSource":"","testCases":[]}`, "invalid_test_cases", 400},
		{"case unknown", `{"title":"T","description":"D","initialSource":"","testCases":[{"inputs":[],"expectedOutput":"","extra":1}]}`, "invalid_test_cases", 400},
		{"inputs missing", `{"title":"T","description":"D","initialSource":"","testCases":[{"expectedOutput":""}]}`, "invalid_test_case", 400},
		{"inputs null", `{"title":"T","description":"D","initialSource":"","testCases":[{"inputs":null,"expectedOutput":""}]}`, "invalid_inputs", 400},
		{"output missing", `{"title":"T","description":"D","initialSource":"","testCases":[{"inputs":[]}]}`, "invalid_test_case", 400},
		{"output large", `{"title":"T","description":"D","initialSource":"","testCases":[{"inputs":[],"expectedOutput":"` + strings.Repeat("x", 65537) + `"}]}`, "expected_output_too_large", 413},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			response := serve(t, handler, http.MethodPost, "/api/challenges", test.body)
			var apiError rawError
			if err := json.Unmarshal(response.Body.Bytes(), &apiError); err != nil || response.Code != test.status || apiError.Code != test.code {
				t.Fatalf("status=%d error=%+v body=%s", response.Code, apiError, response.Body.String())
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
			body, _ := json.Marshal(map[string]any{"title": "T", "description": "D", "initialSource": "", "testCases": test.testCases})
			response := serve(t, handler, http.MethodPost, "/api/challenges", string(body))
			var apiError rawError
			_ = json.Unmarshal(response.Body.Bytes(), &apiError)
			if response.Code != test.status || apiError.Code != test.code {
				t.Fatalf("status=%d error=%+v", response.Code, apiError)
			}
		})
	}
	largeBody := `{"title":"T","description":"D","initialSource":"","testCases":[{"inputs":[],"expectedOutput":"` + strings.Repeat("x", httpapi.MaxChallengeRequestBytes) + `"}]}`
	if response := serve(t, handler, http.MethodPost, "/api/challenges", largeBody); response.Code != 413 {
		t.Fatalf("body limit status=%d", response.Code)
	}
	invalidUTF8 := append([]byte(`{"title":"`), 0xff)
	invalidUTF8 = append(invalidUTF8, []byte(`","description":"D","initialSource":"","testCases":[{"inputs":[],"expectedOutput":""}]}`)...)
	utf8Request := httptest.NewRequest(http.MethodPost, "/api/challenges", strings.NewReader(string(invalidUTF8)))
	utf8Request.Header.Set("Content-Type", "application/json")
	utf8Response := httptest.NewRecorder()
	handler.ServeHTTP(utf8Response, utf8Request)
	if utf8Response.Code != 400 || !strings.Contains(utf8Response.Body.String(), "invalid_json") {
		t.Fatalf("invalid UTF-8 status=%d body=%s", utf8Response.Code, utf8Response.Body.String())
	}
	request := httptest.NewRequest(http.MethodPost, "/api/challenges", strings.NewReader(challengeBody("X")))
	request.Header.Set("Content-Type", "text/plain")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 415 {
		t.Fatalf("media status=%d", response.Code)
	}
}

func TestChallengesHTTPExactLimits(t *testing.T) {
	handler := newChallengesHandler(t)
	inputs := make([]string, execution.MaxTotalInputBytes/execution.MaxInputBytes)
	for index := range inputs {
		inputs[index] = strings.Repeat("x", execution.MaxInputBytes)
	}
	testCases := make([]map[string]any, 20)
	for index := range testCases {
		testCases[index] = map[string]any{"inputs": []string{}, "expectedOutput": ""}
	}
	testCases[0] = map[string]any{"inputs": inputs, "expectedOutput": strings.Repeat("o", 65536)}
	body, _ := json.Marshal(map[string]any{
		"title": strings.Repeat("á", 100), "description": strings.Repeat("d", 16384),
		"initialSource": strings.Repeat("s", execution.MaxSourceBytes), "testCases": testCases,
	})
	response := serve(t, handler, http.MethodPost, "/api/challenges", string(body))
	if response.Code != 201 {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestChallengeStatusValidation(t *testing.T) {
	handler := newChallengesHandler(t)
	created := decodeChallenge(t, serve(t, handler, http.MethodPost, "/api/challenges", challengeBody("X")))
	for _, body := range []string{`{}`, `{"status":null}`, `{"status":"deleted"}`, `{"status":"active","extra":1}`, `{"status":"active"}{}`} {
		response := serve(t, handler, http.MethodPatch, "/api/challenges/"+created.ID+"/status", body)
		if response.Code != 400 {
			t.Fatalf("body=%s status=%d response=%s", body, response.Code, response.Body.String())
		}
	}
}

type failingChallengeStore struct{}

var challengePrivateError = errors.New("SQL /private/challenges.db secret")

func (failingChallengeStore) Create(context.Context, challenges.Values) (challenges.Challenge, error) {
	return challenges.Challenge{}, challengePrivateError
}
func (failingChallengeStore) Get(context.Context, string) (challenges.Challenge, error) {
	return challenges.Challenge{}, challengePrivateError
}
func (failingChallengeStore) List(context.Context, challenges.Status, int, int) ([]challenges.Summary, error) {
	return nil, challengePrivateError
}
func (failingChallengeStore) Update(context.Context, string, challenges.Values) (challenges.Challenge, error) {
	return challenges.Challenge{}, challengePrivateError
}
func (failingChallengeStore) SetStatus(context.Context, string, challenges.Status) (challenges.Challenge, error) {
	return challenges.Challenge{}, challengePrivateError
}

func TestChallengeStoreFailuresAreRedacted(t *testing.T) {
	handler := httpapi.NewHandler(nil, failingChallengeStore{})
	for _, test := range []struct{ method, path, body string }{
		{"POST", "/api/challenges", challengeBody("X")}, {"GET", "/api/challenges", ""},
		{"GET", "/api/challenges/id", ""}, {"PUT", "/api/challenges/id", challengeBody("X")},
		{"PATCH", "/api/challenges/id/status", `{"status":"archived"}`},
	} {
		response := serve(t, handler, test.method, test.path, test.body)
		if response.Code != 500 || strings.Contains(response.Body.String(), "SQL") || strings.Contains(response.Body.String(), "/private") {
			t.Fatalf("%s %s status=%d body=%s", test.method, test.path, response.Code, response.Body.String())
		}
	}
}

func TestChallengeMissingAndMethods(t *testing.T) {
	handler := newChallengesHandler(t)
	for _, test := range []struct{ method, path, body string }{
		{"GET", "/api/challenges/missing", ""}, {"PUT", "/api/challenges/missing", challengeBody("X")},
		{"PATCH", "/api/challenges/missing/status", `{"status":"archived"}`},
	} {
		response := serve(t, handler, test.method, test.path, test.body)
		var apiError rawError
		_ = json.Unmarshal(response.Body.Bytes(), &apiError)
		if response.Code != 404 || apiError.Code != "challenge_not_found" {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	}
	for _, test := range []struct{ method, path string }{{"DELETE", "/api/challenges/id"}, {"PUT", "/api/challenges"}, {"POST", "/api/challenges/id/status"}} {
		if response := serve(t, handler, test.method, test.path, ""); response.Code != 405 || response.Header().Get("Allow") == "" {
			t.Fatalf("%s %s status=%d", test.method, test.path, response.Code)
		}
	}
}
