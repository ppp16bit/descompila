package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/execution"
	"github.com/ppp16bit/tcc-project/backend/internal/httpapi"
	"github.com/ppp16bit/tcc-project/backend/internal/programs"
)

type savedProgram struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Source    string   `json:"source"`
	Inputs    []string `json:"inputs"`
	CreatedAt string   `json:"createdAt"`
	UpdatedAt string   `json:"updatedAt"`
}

func newProgramsHandler(t *testing.T) http.Handler {
	t.Helper()
	store, err := programs.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "caminho.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return httpapi.NewHandler(store)
}

func serve(t *testing.T, handler http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func decodeProgram(t *testing.T, response *httptest.ResponseRecorder) savedProgram {
	t.Helper()
	var program savedProgram
	if err := json.Unmarshal(response.Body.Bytes(), &program); err != nil {
		t.Fatalf("decode program: %v; body=%s", err, response.Body.String())
	}
	return program
}

func TestProgramsHTTPCRUD(t *testing.T) {
	handler := newProgramsHandler(t)
	createdResponse := serve(t, handler, http.MethodPost, "/api/programs", `{"name":"  Meu programa  ","source":"var x =","inputs":["","  Olá \n世界  "]}`)
	created := decodeProgram(t, createdResponse)
	if createdResponse.Code != http.StatusCreated || created.ID == "" || created.Name != "Meu programa" || created.Source != "var x =" || !reflect.DeepEqual(created.Inputs, []string{"", "  Olá \n世界  "}) || createdResponse.Header().Get("Location") != "/api/programs/"+created.ID {
		t.Fatalf("status=%d location=%q program=%+v", createdResponse.Code, createdResponse.Header().Get("Location"), created)
	}
	if _, err := time.Parse(time.RFC3339Nano, created.CreatedAt); err != nil {
		t.Fatalf("createdAt=%q: %v", created.CreatedAt, err)
	}

	getResponse := serve(t, handler, http.MethodGet, "/api/programs/"+created.ID, "")
	got := decodeProgram(t, getResponse)
	if getResponse.Code != http.StatusOK || !reflect.DeepEqual(got, created) {
		t.Fatalf("status=%d got=%+v created=%+v", getResponse.Code, got, created)
	}

	updatedResponse := serve(t, handler, http.MethodPut, "/api/programs/"+created.ID, `{"name":"Mesmo nome","source":"","inputs":[""]}`)
	updated := decodeProgram(t, updatedResponse)
	if updatedResponse.Code != http.StatusOK || updated.ID != created.ID || updated.CreatedAt != created.CreatedAt || updated.Name != "Mesmo nome" || updated.Source != "" || !reflect.DeepEqual(updated.Inputs, []string{""}) {
		t.Fatalf("status=%d updated=%+v", updatedResponse.Code, updated)
	}

	deleteResponse := serve(t, handler, http.MethodDelete, "/api/programs/"+created.ID, "")
	if deleteResponse.Code != http.StatusNoContent || deleteResponse.Body.Len() != 0 {
		t.Fatalf("delete status=%d body=%q", deleteResponse.Code, deleteResponse.Body.String())
	}
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		response := serve(t, handler, method, "/api/programs/"+created.ID, `{"name":"X","source":""}`)
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s missing status=%d body=%s", method, response.Code, response.Body.String())
		}
	}
}

func TestProgramsHTTPListPaginationAndShape(t *testing.T) {
	handler := newProgramsHandler(t)
	empty := serve(t, handler, http.MethodGet, "/api/programs", "")
	var list struct {
		Items  []map[string]any `json:"items"`
		Limit  int              `json:"limit"`
		Offset int              `json:"offset"`
	}
	if err := json.Unmarshal(empty.Body.Bytes(), &list); err != nil || empty.Code != 200 || list.Items == nil || len(list.Items) != 0 || list.Limit != 20 || list.Offset != 0 {
		t.Fatalf("empty status=%d list=%+v err=%v", empty.Code, list, err)
	}
	for _, name := range []string{"Duplicado", "Duplicado", "Terceiro"} {
		response := serve(t, handler, http.MethodPost, "/api/programs", `{"name":"`+name+`","source":""}`)
		if response.Code != http.StatusCreated {
			t.Fatalf("create %q status=%d body=%s", name, response.Code, response.Body.String())
		}
	}
	page := serve(t, handler, http.MethodGet, "/api/programs?limit=2&offset=1", "")
	if err := json.Unmarshal(page.Body.Bytes(), &list); err != nil || page.Code != 200 || len(list.Items) != 2 || list.Limit != 2 || list.Offset != 1 {
		t.Fatalf("page status=%d list=%+v err=%v", page.Code, list, err)
	}
	for _, item := range list.Items {
		if _, hasSource := item["source"]; hasSource {
			t.Fatalf("list leaked source: %v", item)
		}
		if _, hasInputs := item["inputs"]; hasInputs {
			t.Fatalf("list leaked inputs: %v", item)
		}
	}
	for _, target := range []string{
		"/api/programs?limit=0", "/api/programs?limit=101", "/api/programs?limit=x",
		"/api/programs?offset=-1", "/api/programs?offset=x", "/api/programs?other=1",
	} {
		response := serve(t, handler, http.MethodGet, target, "")
		if response.Code != http.StatusBadRequest {
			t.Fatalf("target=%s status=%d", target, response.Code)
		}
	}
}

func TestProgramsHTTPValidation(t *testing.T) {
	handler := newProgramsHandler(t)
	cases := []struct {
		name, body, code string
		status           int
	}{
		{"malformed", `{`, "invalid_json", 400},
		{"extra", `{"name":"N","source":"","id":"x"}`, "invalid_json", 400},
		{"timestamps", `{"name":"N","source":"","createdAt":"x"}`, "invalid_json", 400},
		{"multiple", `{"name":"N","source":""}{}`, "invalid_json", 400},
		{"name missing", `{"source":""}`, "missing_name", 400},
		{"name null", `{"name":null,"source":""}`, "missing_name", 400},
		{"name wrong", `{"name":1,"source":""}`, "invalid_json", 400},
		{"name empty", `{"name":"   ","source":""}`, "invalid_name", 400},
		{"name long", `{"name":"` + strings.Repeat("á", 101) + `","source":""}`, "invalid_name", 400},
		{"source missing", `{"name":"N"}`, "missing_source", 400},
		{"source null", `{"name":"N","source":null}`, "missing_source", 400},
		{"source wrong", `{"name":"N","source":2}`, "invalid_json", 400},
		{"inputs null", `{"name":"N","source":"","inputs":null}`, "invalid_inputs", 400},
		{"inputs wrong", `{"name":"N","source":"","inputs":[1]}`, "invalid_inputs", 400},
		{"source large", `{"name":"N","source":"` + strings.Repeat("x", execution.MaxSourceBytes+1) + `"}`, "source_too_large", 413},
		{"input large", `{"name":"N","source":"","inputs":["` + strings.Repeat("x", execution.MaxInputBytes+1) + `"]}`, "input_too_large", 413},
		{"too many inputs", `{"name":"N","source":"","inputs":[` + strings.TrimSuffix(strings.Repeat(`"",`, execution.MaxInputs+1), ",") + `]}`, "too_many_inputs", 413},
		{"request large", `{"name":"N","source":"` + strings.Repeat("\\n", httpapi.MaxRequestBytes) + `"}`, "request_too_large", 413},
	}
	inputs := make([]string, execution.MaxTotalInputBytes/execution.MaxInputBytes+1)
	for index := range inputs {
		inputs[index] = strings.Repeat("x", execution.MaxInputBytes)
	}
	body, _ := json.Marshal(map[string]any{"name": "N", "source": "", "inputs": inputs})
	response := serve(t, handler, http.MethodPost, "/api/programs", string(body))
	var totalError rawError
	if err := json.Unmarshal(response.Body.Bytes(), &totalError); err != nil || response.Code != 413 || totalError.Code != "inputs_too_large" {
		t.Fatalf("total status=%d error=%+v decode=%v", response.Code, totalError, err)
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			response := serve(t, handler, http.MethodPost, "/api/programs", test.body)
			var apiError rawError
			if err := json.Unmarshal(response.Body.Bytes(), &apiError); err != nil || response.Code != test.status || apiError.Code != test.code || apiError.Message == "" {
				t.Fatalf("status=%d error=%+v decode=%v", response.Code, apiError, err)
			}
		})
	}

	wrongMedia := httptest.NewRequest(http.MethodPost, "/api/programs", strings.NewReader(`{"name":"N","source":""}`))
	wrongMedia.Header.Set("Content-Type", "text/plain")
	mediaResponse := httptest.NewRecorder()
	handler.ServeHTTP(mediaResponse, wrongMedia)
	if mediaResponse.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("media status=%d", mediaResponse.Code)
	}
}

func TestProgramsHTTPInputArrayDistinctions(t *testing.T) {
	handler := newProgramsHandler(t)
	for _, test := range []struct {
		name   string
		body   string
		inputs []string
	}{
		{"absent", `{"name":"A","source":""}`, []string{}},
		{"empty", `{"name":"B","source":"","inputs":[]}`, []string{}},
		{"empty string", `{"name":"C","source":"","inputs":[""]}`, []string{""}},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := serve(t, handler, http.MethodPost, "/api/programs", test.body)
			program := decodeProgram(t, response)
			if response.Code != http.StatusCreated || program.Inputs == nil || !reflect.DeepEqual(program.Inputs, test.inputs) {
				t.Fatalf("status=%d inputs=%#v", response.Code, program.Inputs)
			}
		})
	}
}

func TestProgramsHTTPExactLimitsAndCumulativeBodyLimit(t *testing.T) {
	handler := newProgramsHandler(t)
	exactSource := strings.Repeat("x", execution.MaxSourceBytes)
	body, _ := json.Marshal(map[string]any{"name": "Fonte", "source": exactSource, "inputs": []string{}})
	if response := serve(t, handler, http.MethodPost, "/api/programs", string(body)); response.Code != http.StatusCreated {
		t.Fatalf("exact source status=%d body=%s", response.Code, response.Body.String())
	}

	exactInputs := make([]string, execution.MaxTotalInputBytes/execution.MaxInputBytes)
	for index := range exactInputs {
		exactInputs[index] = strings.Repeat("x", execution.MaxInputBytes)
	}
	body, _ = json.Marshal(map[string]any{"name": "Entradas", "source": "", "inputs": exactInputs})
	if response := serve(t, handler, http.MethodPost, "/api/programs", string(body)); response.Code != http.StatusCreated {
		t.Fatalf("exact inputs status=%d body=%s", response.Code, response.Body.String())
	}

	exactCount := make([]string, execution.MaxInputs)
	body, _ = json.Marshal(map[string]any{"name": "Quantidade", "source": "", "inputs": exactCount})
	if response := serve(t, handler, http.MethodPost, "/api/programs", string(body)); response.Code != http.StatusCreated {
		t.Fatalf("exact count status=%d body=%s", response.Code, response.Body.String())
	}

	body, _ = json.Marshal(map[string]any{"name": "Corpo", "source": exactSource, "inputs": exactInputs})
	response := serve(t, handler, http.MethodPost, "/api/programs", string(body))
	var apiError rawError
	if err := json.Unmarshal(response.Body.Bytes(), &apiError); err != nil || response.Code != http.StatusRequestEntityTooLarge || apiError.Code != "request_too_large" {
		t.Fatalf("cumulative status=%d error=%+v decode=%v", response.Code, apiError, err)
	}
}

func TestProgramsHTTPMethods(t *testing.T) {
	handler := newProgramsHandler(t)
	for _, test := range []struct{ method, target string }{
		{http.MethodPatch, "/api/programs"}, {http.MethodPost, "/api/programs/id"},
	} {
		response := serve(t, handler, test.method, test.target, "")
		var apiError rawError
		_ = json.Unmarshal(response.Body.Bytes(), &apiError)
		if response.Code != http.StatusMethodNotAllowed || apiError.Code != "method_not_allowed" || response.Header().Get("Allow") == "" {
			t.Fatalf("%s %s status=%d error=%+v", test.method, test.target, response.Code, apiError)
		}
	}
}

func TestSavedProgramCanBeReopenedAndExecuted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caminho.db")
	store, err := programs.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	handler := httpapi.NewHandler(store)
	createdResponse := serve(t, handler, http.MethodPost, "/api/programs", `{"name":"Leitura","source":"var idade: numero\nleia idade\nexiba idade","inputs":["10"]}`)
	created := decodeProgram(t, createdResponse)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := programs.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	handler = httpapi.NewHandler(reopened)
	getResponse := serve(t, handler, http.MethodGet, "/api/programs/"+created.ID, "")
	loaded := decodeProgram(t, getResponse)
	payload, _ := json.Marshal(map[string]any{"source": loaded.Source, "inputs": loaded.Inputs})
	executeResponse := serve(t, handler, http.MethodPost, "/api/execute", string(payload))
	var result response
	if err := json.Unmarshal(executeResponse.Body.Bytes(), &result); err != nil || executeResponse.Code != 200 || !result.Succeeded || result.Output != "10\n" || result.InputsConsumed != 1 {
		t.Fatalf("status=%d result=%+v decode=%v", executeResponse.Code, result, err)
	}
}
