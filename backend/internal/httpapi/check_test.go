package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	caminho "github.com/ppp16bit/descompila/caminho"
)

type testSourceChecker func(context.Context, string) (caminho.SourceDiagnostics, error)

func (f testSourceChecker) Check(ctx context.Context, source string) (caminho.SourceDiagnostics, error) {
	return f(ctx, source)
}

func TestCheckSharesIdenticalSourceAndReusesResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ready := make(chan struct{})
		calls := 0
		checks := sourceChecks{checker: testSourceChecker(func(ctx context.Context, _ string) (caminho.SourceDiagnostics, error) {
			calls++
			select {
			case <-ready:
				return caminho.SourceDiagnostics{}, nil
			case <-ctx.Done():
				return caminho.SourceDiagnostics{}, ctx.Err()
			}
		})}
		leader, cancel := context.WithCancel(context.Background())
		defer cancel()
		first := make(chan error, 1)
		follower := make(chan error, 1)
		go func() { _, err := checks.analyze(leader, "escreva 1"); first <- err }()
		synctest.Wait()
		go func() { _, err := checks.analyze(context.Background(), "escreva 1"); follower <- err }()
		synctest.Wait()
		if calls != 1 {
			t.Fatalf("identical concurrent requests called the checker %d times", calls)
		}
		if _, err := checks.analyze(context.Background(), "escreva 2"); !errors.Is(err, errSourceCheckBusy) {
			t.Fatalf("another source must respect the existing concurrency limit: %v", err)
		}
		cancel()
		if err := <-first; !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled requester: %v", err)
		}
		close(ready)
		if err := <-follower; err != nil {
			t.Fatalf("cancelling one requester interrupted the shared check: %v", err)
		}
		if _, err := checks.analyze(context.Background(), "escreva 1"); err != nil || calls != 1 {
			t.Fatalf("cached analysis called checker %d times: %v", calls, err)
		}

		time.Sleep(sourceCheckTTL)
		if _, err := checks.analyze(context.Background(), "escreva 1"); err != nil || calls != 2 {
			t.Fatalf("expired analysis called checker %d times: %v", calls, err)
		}
	})
}

func TestCheckCancelsAbandonedAnalysisAndRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		checks := sourceChecks{checker: testSourceChecker(func(ctx context.Context, _ string) (caminho.SourceDiagnostics, error) {
			calls++
			if calls == 1 {
				<-ctx.Done()
				return caminho.SourceDiagnostics{}, ctx.Err()
			}
			return caminho.SourceDiagnostics{}, nil
		})}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() { _, err := checks.analyze(ctx, "escreva 1"); done <- err }()
		synctest.Wait()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled requester: %v", err)
		}
		synctest.Wait()
		if _, err := checks.analyze(context.Background(), "escreva 1"); err != nil || calls != 2 {
			t.Fatalf("cancelled analysis must free its slot and skip the cache: %d calls, %v", calls, err)
		}
	})
}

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
