package httpapi_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/execution"
)

func TestHTTPOutputLimitPreservesAcceptedOutput(t *testing.T) {
	// Two complete writes reach exactly 64 KiB. The second write remains in
	// output even though its callback returns the limit error.
	text := strings.Repeat("a", execution.MaxOutputBytes/2-1)
	program := "var s = \"" + text + "\"\nescreva s\nescreva s\nescreva s\n"
	status, got := source(t, program, nil)
	if status != 422 || got.Error == nil || got.Error.Code != "output_limit_exceeded" || !got.Started || got.Succeeded || got.Cancelled || len(got.Output) != execution.MaxOutputBytes {
		t.Fatalf("status=%d output=%d result=%+v", status, len(got.Output), got)
	}
	if got.Output != text+"\n"+text+"\n" {
		t.Fatal("accepted output changed or a later write leaked")
	}
	outputs := 0
	for _, event := range got.Events {
		if event.Category == "output" {
			outputs++
		}
	}
	if outputs != 1 {
		t.Fatalf("expected one accepted output event before the stopping write, got %d", outputs)
	}
}

func TestHTTPInfiniteLoopStopsAtEventCount(t *testing.T) {
	status, got := source(t, "enquanto verdadeiro:\n    var x = 1\n", nil)
	if status != 422 || got.Error == nil || got.Error.Code != "event_limit_exceeded" || got.Cancelled || got.Succeeded || got.Output != "" || len(got.Events) != execution.MaxEvents {
		t.Fatalf("status=%d events=%d result=%+v", status, len(got.Events), got.Error)
	}
	if got.Events[0].Category != "execution_started" {
		t.Fatalf("first accepted event=%s", got.Events[0].Category)
	}
}

func TestHTTPLargeEventsStopAtByteLimit(t *testing.T) {
	text := strings.Repeat("z", 16000)
	status, got := source(t, "var s = \""+text+"\"\nenquanto verdadeiro:\n    var t = s\n", nil)
	if status != 422 || got.Error == nil || got.Error.Code != "event_limit_exceeded" || got.Output != "" || len(got.Events) == 0 || len(got.Events) >= execution.MaxEvents {
		t.Fatalf("status=%d events=%d error=%+v", status, len(got.Events), got.Error)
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
