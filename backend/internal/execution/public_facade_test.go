package execution_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	caminho "github.com/ppp16bit/descompila/caminho"
)

func TestPublicRun(t *testing.T) {
	var output strings.Builder
	var events []caminho.Event
	ctx := context.WithValue(context.Background(), contextKey{}, "consumer")
	result := caminho.Run(ctx, "var nome: texto\nleia nome\nescreva \"Olá, $nome\"\n", caminho.Host{
		Read: func(received context.Context, request caminho.InputRequest) (string, error) {
			if received != ctx || request.Name != "nome" || request.Type != caminho.TypeText || request.Position.Line != 2 {
				t.Fatalf("unexpected request/context: %+v", request)
			}
			return "Ana", nil
		},
		Write: func(_ context.Context, text string) error {
			_, err := output.WriteString(text)
			return err
		},
		Emit: func(_ context.Context, event caminho.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if !result.Succeeded() || output.String() != "Olá, Ana\n" {
		t.Fatalf("result=%+v output=%q", result, output.String())
	}
	if len(events) < 2 || events[0].Category != caminho.EventExecutionStarted || events[len(events)-1].Category != caminho.EventExecutionFinished {
		t.Fatalf("unexpected events: %+v", events)
	}
	var read *caminho.ReadEventData
	for _, event := range events {
		if event.Category == caminho.EventReadCompleted {
			read = event.Read
		}
	}
	if read == nil || read.Value.Type != caminho.TypeText || read.Value.Text != "Ana" {
		t.Fatalf("unexpected read payload: %+v", read)
	}
}

type contextKey struct{}

func TestPublicDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name, source      string
		selectDiagnostics func(caminho.ExecutionResult) []caminho.Diagnostic
	}{
		{"lexical", "escreva @\n", func(r caminho.ExecutionResult) []caminho.Diagnostic { return r.LexicalDiagnostics }},
		{"syntactic", "var =\n", func(r caminho.ExecutionResult) []caminho.Diagnostic { return r.SyntacticDiagnostics }},
		{"semantic", "escreva ausente\n", func(r caminho.ExecutionResult) []caminho.Diagnostic { return r.SemanticDiagnostics }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unexpected := func() { t.Fatal("invalid source invoked a callback") }
			r := caminho.Run(context.Background(), tc.source, caminho.Host{
				Read:  func(context.Context, caminho.InputRequest) (string, error) { unexpected(); return "", nil },
				Write: func(context.Context, string) error { unexpected(); return nil },
				Emit:  func(context.Context, caminho.Event) error { unexpected(); return nil },
			})
			d := tc.selectDiagnostics(r)
			if r.Succeeded() || r.Started || r.Cancelled || r.Err != nil || len(d) == 0 || d[0].Line < 1 || d[0].Column < 1 || d[0].Message == "" {
				t.Fatalf("unexpected diagnostics: %+v", r)
			}
		})
	}
	r := caminho.Run(nil, "escreva 1 / 0\n", caminho.Host{})
	if r.Succeeded() || !r.Started || r.Err != nil || len(r.RuntimeDiagnostics) != 1 {
		t.Fatalf("unexpected runtime diagnostic: %+v", r)
	}
}

func TestPublicErrorsAndCancellation(t *testing.T) {
	cause := errors.New("transport failed")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := caminho.Run(ctx, "escreva 1\n", caminho.Host{
		Write: func(context.Context, string) error { cancel(); return cause },
	})
	var hostError *caminho.HostError
	if r.Succeeded() || !r.Cancelled || !errors.Is(r.Err, context.Canceled) || !errors.Is(r.Err, cause) || !errors.As(r.Err, &hostError) {
		t.Fatalf("lost error identity or cancellation: %+v", r)
	}
	for _, tc := range []struct {
		source string
		want   error
	}{
		{"escreva 1\n", caminho.ErrWriteCallbackMissing},
		{"var n: numero\nleia n\n", caminho.ErrReadCallbackMissing},
	} {
		r := caminho.Run(nil, tc.source, caminho.Host{})
		if !errors.Is(r.Err, tc.want) || !errors.As(r.Err, &hostError) {
			t.Fatalf("missing callback error: %+v", r)
		}
	}
}
