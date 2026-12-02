package rooms

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/execution"
	caminho "github.com/ppp16bit/descompila/caminho"
)

func copyFixture() execution.Result {
	return execution.Result{
		Output: "original\n", InputsConsumed: 1, InputsRemaining: 2,
		Events: []any{map[string]any{"items": []any{map[string]any{"texts": []string{"", " á\n"}, "bytes": []byte{1, 2}}}}},
		Language: caminho.ExecutionResult{Started: true,
			LexicalDiagnostics:   []caminho.Diagnostic{{Message: "lexical", Line: 1, Column: 2}},
			SyntacticDiagnostics: []caminho.Diagnostic{{Message: "syntactic", Line: 3, Column: 4}},
			SemanticDiagnostics:  []caminho.Diagnostic{{Message: "semantic", Line: 5, Column: 6}},
			RuntimeDiagnostics:   []caminho.Diagnostic{{Message: "runtime", Line: 7, Column: 8}},
		},
	}
}

func mutateResult(value *execution.Result) {
	value.Output = "changed"
	value.InputsConsumed = 99
	value.InputsRemaining = 88
	value.Language.Started = false
	value.Language.Cancelled = true
	value.Language.Err = errors.New("replacement error")
	value.Language.LexicalDiagnostics[0].Message = "changed"
	value.Language.SyntacticDiagnostics[0].Line = 999
	value.Language.SemanticDiagnostics[0].Column = 999
	value.Language.RuntimeDiagnostics[0] = caminho.Diagnostic{}
	data := value.Events[0].(map[string]any)
	item := data["items"].([]any)[0].(map[string]any)
	item["texts"].([]string)[0] = "changed"
	item["bytes"].([]byte)[0] = 9
	data["extra"] = []any{"new"}
	value.Events = append(value.Events, "new event")
}

// Includes the original output-only aliasing regression, then checks all other
// mutable result fields and references retained by both producer and readers.
func TestExecutionCopiesIsolateProducerAndEveryQuery(t *testing.T) {
	m, _ := testManager(t)
	r, p := membership(t, m)
	produced := copyFixture()
	status, err := m.StartExecution(r.RoomID, p.ResumeToken, "", 0, func(context.Context, string, []string) execution.Result { return produced })
	if err != nil {
		t.Fatal(err)
	}
	waitExecution(t, m, r.RoomID) // Producer mutation starts only after handoff.
	mutateResult(&produced)
	first, err := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
	if err != nil || !reflect.DeepEqual(*first.Result, copyFixture()) {
		t.Fatalf("producer changed stored result: %+v %v", first.Result, err)
	}
	second, err := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
	if err != nil {
		t.Fatal(err)
	}
	if first.Result == second.Result {
		t.Fatal("queries share result pointer")
	}
	mutateResult(first.Result)
	if !reflect.DeepEqual(*second.Result, copyFixture()) {
		t.Fatal("queries share diagnostics/events/collections")
	}
	again, err := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
	if err != nil || !reflect.DeepEqual(*again.Result, copyFixture()) {
		t.Fatal("query changed stored result", err)
	}
}

func TestExecutionCopiesConcurrentReadersAndRetainedProducer(t *testing.T) {
	m, _ := testManager(t)
	r, p := membership(t, m)
	produced := copyFixture()
	status, err := m.StartExecution(r.RoomID, p.ResumeToken, "", 0, func(context.Context, string, []string) execution.Result { return produced })
	if err != nil {
		t.Fatal(err)
	}
	waitExecution(t, m, r.RoomID)
	start := make(chan struct{})
	failures := make(chan error, 8)
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < 100; i++ {
				value, err := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
				if err != nil {
					failures <- err
					return
				}
				if !reflect.DeepEqual(*value.Result, copyFixture()) {
					failures <- errors.New("stored data changed")
					return
				}
				mutateResult(value.Result)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 100; i++ {
			mutateResult(&produced)
		}
	}()
	close(start)
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
}

func TestExecutionCopiesPreserveAbsentResultsErrorsAndCancellation(t *testing.T) {
	m, _ := testManager(t)
	r, p := membership(t, m)
	if _, err := m.GetExecution(r.RoomID, p.ResumeToken, "missing"); !errors.Is(err, ErrExecutionNotFound) {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	status, err := m.StartExecution(r.RoomID, p.ResumeToken, "", 0, func(ctx context.Context, _ string, _ []string) execution.Result {
		close(entered)
		<-release
		return execution.Result{Language: caminho.ExecutionResult{Cancelled: true, Err: &caminho.HostError{Operation: "test", Err: ctx.Err()}}}
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, entered)
	value, err := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
	if err != nil || value.Result != nil {
		t.Fatal("running result must stay absent", err)
	}
	m.CancelExecution(r.RoomID, p.ResumeToken, status.ID)
	close(release)
	waitExecution(t, m, r.RoomID)
	first, _ := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
	second, _ := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
	var cause *caminho.HostError
	if first.Result.Language.Err != second.Result.Language.Err || !errors.Is(second.Result.Language.Err, context.Canceled) || !errors.As(second.Result.Language.Err, &cause) {
		t.Fatal("error identity/chain was not preserved")
	}
	if !second.Result.Language.Cancelled || second.Status.CancellationReason != "cancelled" {
		t.Fatal("cancellation changed")
	}
	first.Result.Language.Err = nil
	first.Result.Language.Cancelled = false
	if second.Result.Language.Err == nil || !second.Result.Language.Cancelled {
		t.Fatal("language structs share mutable state")
	}
}

func TestExecutionCopyFailureDoesNotPublishUnownedDataOrLoseErrorCause(t *testing.T) {
	m, _ := testManager(t)
	r, p := membership(t, m)
	cause := errors.New("host failure")
	host := &caminho.HostError{Operation: "test", Err: cause}
	producer := execution.Result{Output: "partial\n", Events: []any{"safe", &struct{ Items []string }{[]string{"unowned"}}}, Language: caminho.ExecutionResult{Started: true, Err: host}}
	status, err := m.StartExecution(r.RoomID, p.ResumeToken, "", 0, func(context.Context, string, []string) execution.Result { return producer })
	if err != nil {
		t.Fatal(err)
	}
	waitExecution(t, m, r.RoomID)
	producer.Events[0] = "changed"
	value, err := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
	var found *caminho.HostError
	if err != nil || value.Status.State != "finished" || value.Result.Output != "partial\n" || !reflect.DeepEqual(value.Result.Events, []any{"safe"}) || !errors.Is(value.Result.Language.Err, cause) || !errors.As(value.Result.Language.Err, &found) || found != host {
		t.Fatalf("unsafe publication or error cause lost: %+v %v", value, err)
	}
	if execution.ClassifyError(value.Result.Language) != execution.ErrorExecution {
		t.Fatal("copy error not classified as integration failure")
	}
}
