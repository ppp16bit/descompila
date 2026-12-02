package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckReportsStaticDiagnosticsWithoutRunning(t *testing.T) {
	handler := NewHandler(nil)
	for _, tt := range []struct {
		name, source                 string
		lexical, syntactic, semantic bool
	}{
		{name: "lexical", source: `escreva "`, lexical: true, syntactic: true},
		{name: "syntactic", source: "escreva", syntactic: true},
		{name: "semantic", source: "escreva desconhecido", semantic: true},
		{name: "mixed", source: "escreva pontos\nescreva \"\nescreva saldo", lexical: true, syntactic: true, semantic: true},
		{name: "requires runtime", source: "var n: numero\nleia n\nescreva n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(map[string]string{"source": tt.source})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(http.MethodPost, "/api/check", bytes.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
			}
			var report map[string][]diagnosticDTO
			if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if len(report) != 3 {
				t.Fatalf("expected only diagnostic stages: %+v", report)
			}
			for stage, expected := range map[string]bool{
				"lexicalDiagnostics": tt.lexical, "syntacticDiagnostics": tt.syntactic, "semanticDiagnostics": tt.semantic,
			} {
				issues := report[stage]
				if issues == nil || expected != (len(issues) != 0) {
					t.Fatalf("unexpected %s: %+v", stage, issues)
				}
			}
		})
	}
	r := httptest.NewRequest(http.MethodPost, "/api/check", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing source: HTTP %d", w.Code)
	}
}

func TestCheckAttachesHintsToTheRightDiagnostic(t *testing.T) {
	source := "var idade = 11\nse idade >= \"dez\"\n    escreva pontos\nescreva \""
	body, err := json.Marshal(map[string]string{"source": source})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/check", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	NewHandler(nil).ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
	}
	var report map[string][]sourceDiagnosticDTO
	if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		line    int
		example string
	}{
		"missing_block_colon":  {line: 2, example: "se 11 >= 10:\n    escreva \"Pode participar\""},
		"incompatible_types":   {line: 2, example: "10 >= 2"},
		"undeclared_variable":  {line: 3, example: "var pontos = 0"},
		"unterminated_string":  {line: 4, example: `escreva "Olá!"`},
		"missing_output_value": {line: 4, example: `escreva "Olá!"`},
	}
	for _, stage := range []string{"lexicalDiagnostics", "syntacticDiagnostics", "semanticDiagnostics"} {
		for _, issue := range report[stage] {
			if issue.Hint == nil {
				continue
			}
			expected, ok := want[issue.Hint.Code]
			if !ok || issue.Line != expected.line || issue.Hint.Example != expected.example || issue.Hint.Message == "" {
				t.Fatalf("unexpected hint on %s issue at %d:%d: %+v", stage, issue.Line, issue.Column, issue.Hint)
			}
			delete(want, issue.Hint.Code)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing hints: %+v", want)
	}
}
