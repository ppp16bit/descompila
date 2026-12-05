package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/httpapi"
)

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

type response struct {
	Output             string `json:"output"`
	LexicalDiagnostics []struct {
		Message      string
		Line, Column int
	} `json:"lexicalDiagnostics"`
	SyntacticDiagnostics []struct {
		Message      string
		Line, Column int
	} `json:"syntacticDiagnostics"`
	SemanticDiagnostics []struct {
		Message      string
		Line, Column int
	} `json:"semanticDiagnostics"`
	RuntimeDiagnostics []struct {
		Message      string
		Line, Column int
		Hint         *struct{ Code, Message, Example string }
	} `json:"runtimeDiagnostics"`
	Events []struct {
		Category      string
		Data          json.RawMessage
		ScopePath     []int
		BindingScope  int
		CanonicalName string
	} `json:"events"`
	TraceTruncated  bool `json:"traceTruncated"`
	Started         bool `json:"started"`
	Succeeded       bool `json:"succeeded"`
	Cancelled       bool `json:"cancelled"`
	InputsConsumed  int  `json:"inputsConsumed"`
	InputsRemaining int  `json:"inputsRemaining"`
	Error           *struct {
		Code, Message string
		Hint          *struct{ Code, Message, Example string }
	} `json:"error"`
}

func TestHTTPRuntimeGuidance(t *testing.T) {
	_, division := source(t, "escreva 10 / 0", nil)
	if len(division.RuntimeDiagnostics) != 1 || division.RuntimeDiagnostics[0].Hint == nil ||
		division.RuntimeDiagnostics[0].Hint.Code != "division_by_zero" {
		t.Fatalf("missing division guidance: %+v", division.RuntimeDiagnostics)
	}
	_, input := sourceInputs(t, "var idade: numero\nleia idade", []string{"dez"}, nil)
	if len(input.RuntimeDiagnostics) != 1 || input.RuntimeDiagnostics[0].Hint == nil ||
		input.RuntimeDiagnostics[0].Hint.Code != "invalid_number_input" {
		t.Fatalf("missing input guidance: %+v", input.RuntimeDiagnostics)
	}
}

func request(t *testing.T, body string, ctx context.Context) (int, response) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/api/execute", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if ctx != nil {
		r = r.WithContext(ctx)
	}
	w := httptest.NewRecorder()
	httpapi.NewHandler(nil).ServeHTTP(w, r)
	var got response
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v; body: %s", err, w.Body.String())
	}
	return w.Code, got
}

func source(t *testing.T, text string, ctx context.Context) (int, response) {
	t.Helper()
	b, err := json.Marshal(map[string]string{"source": text})
	if err != nil {
		t.Fatal(err)
	}
	return request(t, string(b), ctx)
}

func sourceInputs(t *testing.T, text string, inputs []string, ctx context.Context) (int, response) {
	t.Helper()
	b, err := json.Marshal(map[string]any{"source": text, "inputs": inputs})
	if err != nil {
		t.Fatal(err)
	}
	return request(t, string(b), ctx)
}

func TestHTTPValid(t *testing.T) {
	status, got := source(t, "escreva 2 + 3\nescreva \"fim\"\n", nil)
	if status != 200 || !got.Started || !got.Succeeded || got.Cancelled || got.Error != nil || got.Output != "5\nfim\n" {
		t.Fatalf("status=%d, response=%+v", status, got)
	}
	if got.LexicalDiagnostics == nil || got.SyntacticDiagnostics == nil || got.SemanticDiagnostics == nil || got.RuntimeDiagnostics == nil {
		t.Fatal("diagnostics must be arrays")
	}
	if len(got.Events) < 4 || got.Events[0].Category != "execution_started" || got.Events[len(got.Events)-1].Category != "execution_finished" {
		t.Fatalf("events=%+v", got.Events)
	}
	var outputs []string
	for _, event := range got.Events {
		if event.Category == "output" {
			var data struct {
				Value struct {
					Type  string
					Value any
				}
			}
			if err := json.Unmarshal(event.Data, &data); err != nil {
				t.Fatal(err)
			}
			outputs = append(outputs, fmt.Sprint(data.Value.Value))
		}
	}
	if len(outputs) != 2 || outputs[0] != "5" || outputs[1] != "fim" {
		t.Fatalf("outputs=%v", outputs)
	}
}

func TestHTTPDiagnostics(t *testing.T) {
	cases := []struct {
		name, source string
		stage        string
		started      bool
	}{
		{"lexical", "escreva @\n", "lexical", false},
		{"syntactic", "var =\n", "syntactic", false},
		{"semantic", "escreva ausente\n", "semantic", false},
		{"runtime", "escreva 1 / 0\n", "runtime", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, got := source(t, tc.source, nil)
			var found bool
			switch tc.stage {
			case "lexical":
				found = len(got.LexicalDiagnostics) > 0 && got.LexicalDiagnostics[0].Line > 0
			case "syntactic":
				found = len(got.SyntacticDiagnostics) > 0 && got.SyntacticDiagnostics[0].Line > 0
			case "semantic":
				found = len(got.SemanticDiagnostics) > 0 && got.SemanticDiagnostics[0].Line > 0
			case "runtime":
				found = len(got.RuntimeDiagnostics) > 0 && got.RuntimeDiagnostics[0].Line > 0
			}
			if status != 200 || got.Succeeded || got.Started != tc.started || got.Error != nil || !found {
				t.Fatalf("status=%d, response=%+v", status, got)
			}
		})
	}
}

func TestHTTPReadWithoutInputIsExhausted(t *testing.T) {
	status, got := source(t, "var nome: texto\nescreva \"antes\"\nleia nome\n", nil)
	if status != 422 || got.Error == nil || got.Error.Code != "input_exhausted" || !got.Started || got.Succeeded || got.Output != "antes\n" || got.InputsConsumed != 0 || got.InputsRemaining != 0 {
		t.Fatalf("status=%d, response=%+v", status, got)
	}
	if got.Error.Hint == nil || got.Error.Hint.Code != "missing_input" {
		t.Fatalf("missing input guidance: %+v", got.Error)
	}
	var found bool
	for _, event := range got.Events {
		if event.Category == "read_requested" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing read request event")
	}
}

func TestHTTPReadInSkippedBranchDoesNotRequestInput(t *testing.T) {
	status, got := sourceInputs(t, "var n: numero\nse falso:\n    leia n\nescreva 1\n", []string{"42"}, nil)
	if status != 200 || !got.Succeeded || got.Output != "1\n" || got.Error != nil || got.InputsConsumed != 0 || got.InputsRemaining != 1 {
		t.Fatalf("status=%d result=%+v", status, got)
	}
	for _, event := range got.Events {
		if event.Category == "read_requested" {
			t.Fatal("skipped branch requested input")
		}
	}
}

func TestHTTPBadRequests(t *testing.T) {
	cases := []struct {
		name, body string
		status     int
		code       string
	}{
		{"malformed", `{`, 400, "invalid_json"},
		{"missing", `{}`, 400, "missing_source"},
		{"null", `{"source":null}`, 400, "missing_source"},
		{"wrong type", `{"source":3}`, 400, "invalid_json"},
		{"extra", `{"source":"escreva 1","extra":1}`, 400, "invalid_json"},
		{"trailing", `{"source":"escreva 1"}{}`, 400, "invalid_json"},
		{"large source", `{"source":"` + strings.Repeat("x", execution.MaxSourceBytes+1) + `"}`, 413, "source_too_large"},
		{"large body", `{"source":"` + strings.Repeat("x", 131073) + `"}`, 413, "request_too_large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/execute", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			httpapi.NewHandler(nil).ServeHTTP(w, r)
			var got struct{ Code, Message string }
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || got.Code != tc.code || got.Message == "" {
				t.Fatalf("status=%d, error=%+v", w.Code, got)
			}
		})
	}
	w := httptest.NewRecorder()
	httpapi.NewHandler(nil).ServeHTTP(w, httptest.NewRequest("GET", "/api/execute", nil))
	if w.Code != 405 {
		t.Fatalf("GET=%d", w.Code)
	}
	r := httptest.NewRequest("POST", "/api/execute", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "text/plain")
	w = httptest.NewRecorder()
	httpapi.NewHandler(nil).ServeHTTP(w, r)
	if w.Code != 415 {
		t.Fatalf("wrong media type=%d", w.Code)
	}
}

func TestHTTPCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	status, got := source(t, "enquanto verdadeiro:\n    escreva 1\n", ctx)
	if status != 408 || !got.Cancelled || got.Succeeded || got.Error == nil || got.Error.Code != "cancelled" || got.Output != "" {
		t.Fatalf("status=%d, response=%+v", status, got)
	}
}
