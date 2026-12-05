package httpapi_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/execution"
)

func TestHTTPOutputLimitPreservesAcceptedOutput(t *testing.T) {
	// The write reaching exactly 64 KiB is kept even though the host then stops.
	chunk := strings.Repeat("a", 4095)
	program := "var texto_saida = \"" + chunk + "\"\npara i em 1..17:\n    escreva texto_saida"
	status, got := source(t, program, nil)
	if status != 422 || got.Error == nil || got.Error.Code != "output_limit_exceeded" || !got.Started || got.Succeeded || got.Cancelled {
		t.Fatalf("status=%d output=%d error=%+v truncated=%v", status, len(got.Output), got.Error, got.TraceTruncated)
	}
	if got.Output != strings.Repeat(chunk+"\n", execution.MaxOutputBytes/4096) {
		t.Fatal("accepted output changed or a later write leaked")
	}
}

func TestHTTPExecutionContinuesAfterTruncatedTrace(t *testing.T) {
	status, got := source(t, "para i em 1..2500:\n    var x = i\nescreva 7", nil)
	if status != 200 || got.Error != nil || !got.Succeeded || !got.TraceTruncated || got.Output != "7\n" || len(got.Events) == 0 {
		t.Fatalf("status=%d events=%d error=%+v truncated=%v output=%q", status, len(got.Events), got.Error, got.TraceTruncated, got.Output)
	}
	if got.Events[0].Category != "execution_started" {
		t.Fatalf("first accepted event=%s", got.Events[0].Category)
	}
}

func TestHTTPOversizedEventKeepsExecutionResult(t *testing.T) {
	large := strings.Repeat("z", execution.MaxSingleEventBytes)
	status, got := source(t, "var s = \""+large+"\"\nescreva 3", nil)
	if status != 200 || got.Error != nil || !got.Succeeded || got.Output != "3\n" || !got.TraceTruncated || len(got.Events) != 1 {
		t.Fatalf("status=%d events=%d error=%+v truncated=%v", status, len(got.Events), got.Error, got.TraceTruncated)
	}
}

func TestHTTPTraceLimitPreservesLaterStepLimit(t *testing.T) {
	status, got := source(t, "enquanto verdadeiro:\n    var x = 1", nil)
	if status != 422 || got.Error == nil || got.Error.Code != "step_limit_exceeded" || !got.TraceTruncated || len(got.Events) == 0 {
		t.Fatalf("status=%d error=%+v events=%d truncated=%v", status, got.Error, len(got.Events), got.TraceTruncated)
	}
}

func TestHTTPTraceCanBeDisabled(t *testing.T) {
	status, got := request(t, `{"source":"var idade: numero\nleia idade\nescreva idade","inputs":["7"],"trace":false}`, nil)
	if status != 200 || !got.Succeeded || got.Output != "7\n" || got.InputsConsumed != 1 || got.Events == nil || len(got.Events) != 0 || got.TraceTruncated {
		t.Fatalf("status=%d result=%+v", status, got)
	}
}

func TestHTTPTraceModesHaveEquivalentOutputAndRuntimeDiagnostics(t *testing.T) {
	const body = `{"source":"var idade: numero\nleia idade\nescreva idade\nescreva 1 / 0","inputs":["7"],"trace":`
	withStatus, with := request(t, body+"true}", nil)
	withoutStatus, without := request(t, body+"false}", nil)
	if withStatus != withoutStatus || len(with.Events) == 0 || len(without.Events) != 0 || with.Output != "7\n" || len(with.RuntimeDiagnostics) != 1 {
		t.Fatalf("unexpected trace mode results: with=%+v without=%+v", with, without)
	}
	with.Events, without.Events = nil, nil
	if !reflect.DeepEqual(with, without) {
		t.Fatalf("trace changed execution effects: with=%+v without=%+v", with, without)
	}
}

func TestHTTPDeadlineAppliesAfterValidation(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	for _, program := range []string{"escreva @\n", "var =\n", "escreva ausente\n"} {
		status, got := source(t, program, ctx)
		if status != 200 || got.Started || got.Cancelled || got.Error != nil || (len(got.LexicalDiagnostics)+len(got.SyntacticDiagnostics)+len(got.SemanticDiagnostics) == 0) {
			t.Fatalf("validation with expired context: status=%d result=%+v", status, got)
		}
	}
	status, got := source(t, "escreva 1\n", ctx)
	if status != 408 || !got.Cancelled || got.Error == nil || got.Error.Code != "cancelled" || got.Output != "" {
		t.Fatalf("execution with expired context: status=%d result=%+v", status, got)
	}
}
