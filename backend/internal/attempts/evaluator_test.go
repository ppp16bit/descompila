package attempts

import (
	"context"
	"testing"
	"time"

	caminho "github.com/ppp16bit/descompila/caminho"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/execution"
)

func testExecutionService() *execution.Service {
	return execution.NewService(func(caminho.Event) (any, error) { return struct{}{}, nil })
}

func attemptFor(source string, cases ...challenges.TestCase) Attempt {
	return Attempt{Source: source, Snapshot: challenges.Challenge{TestCases: cases}, TotalCount: len(cases)}
}

func TestEvaluatorCorrectWrongAndIsolatedCases(t *testing.T) {
	service := testExecutionService()
	evaluator := NewEvaluator(service)
	source := "var valor: numero\nleia valor\nexiba valor * 2"
	correct := attemptFor(source,
		challenges.TestCase{Inputs: []string{"5"}, ExpectedOutput: "10\n"},
		challenges.TestCase{Inputs: []string{"8"}, ExpectedOutput: "16\n"},
	)
	completion, err := evaluator.Evaluate(t.Context(), correct.Source, correct.Snapshot.TestCases, nil)
	if err != nil || completion.State != StateCompleted || completion.PassedCount != 2 || len(completion.Results) != 2 {
		t.Fatalf("completion=%+v err=%v", completion, err)
	}
	for index, result := range completion.Results {
		if result.Status != CasePassed || result.InputsConsumed != 1 || result.InputsRemaining != 0 || result.Index != index {
			t.Fatalf("result[%d]=%+v", index, result)
		}
	}

	wrong := correct
	wrong.Source = "var valor: numero\nleia valor\nexiba valor * 3"
	completion, err = evaluator.Evaluate(t.Context(), wrong.Source, wrong.Snapshot.TestCases, nil)
	if err != nil || completion.PassedCount != 0 {
		t.Fatalf("completion=%+v err=%v", completion, err)
	}
	for _, result := range completion.Results {
		if result.Status != CaseWrongOutput {
			t.Fatalf("result=%+v", result)
		}
	}
}

func TestEvaluatorAnalysisRuntimeInputAndLimits(t *testing.T) {
	evaluator := NewEvaluator(testExecutionService())
	tests := []struct {
		name   string
		source string
		cases  []challenges.TestCase
		first  CaseStatus
		code   string
	}{
		{"analysis", "exiba inexistente", []challenges.TestCase{{}, {}}, CaseExecutionError, "analysis_error"},
		{"runtime", "exiba 1 / 0", []challenges.TestCase{{}}, CaseExecutionError, "execution_error"},
		{"input", "var valor: numero\nleia valor\nexiba valor", []challenges.TestCase{{Inputs: []string{}}}, CaseExecutionError, "input_exhausted"},
		{"limit", "enquanto verdadeiro:\n    exiba \"x\"", []challenges.TestCase{{}}, CaseLimitExceeded, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			completion, err := evaluator.Evaluate(t.Context(), test.source, test.cases, nil)
			if err != nil || len(completion.Results) != len(test.cases) || completion.Results[0].Status != test.first {
				t.Fatalf("completion=%+v err=%v", completion, err)
			}
			if test.code != "" && (completion.Results[0].Error == nil || completion.Results[0].Error.Code != test.code) {
				t.Fatalf("error=%+v", completion.Results[0].Error)
			}
			if test.name == "analysis" && completion.Results[1].Status != CaseNotRun {
				t.Fatalf("second=%+v", completion.Results[1])
			}
		})
	}
}

func TestEvaluatorCancellationAndIndependentCaseTimeout(t *testing.T) {
	evaluator := NewEvaluator(testExecutionService())
	infinite := attemptFor("enquanto verdadeiro:\n    var valor = 1", challenges.TestCase{}, challenges.TestCase{})
	evaluator.caseTimeout = time.Nanosecond
	evaluator.evaluationLimit = time.Second
	completion, err := evaluator.Evaluate(t.Context(), infinite.Source, infinite.Snapshot.TestCases, nil)
	if err != nil || completion.State != StateCompleted || len(completion.Results) != 2 {
		t.Fatalf("completion=%+v err=%v", completion, err)
	}
	for _, result := range completion.Results {
		if result.Status != CaseCancelled || result.Error == nil || result.Error.Code != "case_timeout" {
			t.Fatalf("result=%+v", result)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	completion, err = evaluator.Evaluate(ctx, infinite.Source, infinite.Snapshot.TestCases, nil)
	if err != nil || completion.State != StateInterrupted || completion.InterruptionReason != "cancelled" {
		t.Fatalf("completion=%+v err=%v", completion, err)
	}
	for _, result := range completion.Results {
		if result.Status != CaseNotRun {
			t.Fatalf("result=%+v", result)
		}
	}

	evaluator = NewEvaluator(testExecutionService())
	evaluator.evaluationLimit = time.Nanosecond
	completion, err = evaluator.Evaluate(t.Context(), infinite.Source, infinite.Snapshot.TestCases, nil)
	if err != nil || completion.State != StateInterrupted || completion.InterruptionReason != "evaluation_timeout" {
		t.Fatalf("total timeout completion=%+v err=%v", completion, err)
	}
	for _, result := range completion.Results {
		if result.Status != CaseNotRun || result.Error == nil || result.Error.Code != "evaluation_timeout" {
			t.Fatalf("total timeout result=%+v", result)
		}
	}
}

func TestEvaluatorCancellationDuringLastProgress(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	evaluator := NewEvaluator(testExecutionService())
	attempt := attemptFor("exiba 1", challenges.TestCase{ExpectedOutput: "1\n"})
	completion, err := evaluator.Evaluate(ctx, attempt.Source, attempt.Snapshot.TestCases, func(results []CaseResult, passed int) error {
		cancel()
		return nil
	})
	if err != nil || completion.State != StateInterrupted || completion.InterruptionReason != "cancelled" || len(completion.Results) != 1 || completion.Results[0].Status != CasePassed {
		t.Fatalf("completion=%+v err=%v", completion, err)
	}
}

func TestEvaluatorLimitAndCancellationPreserveBothCauses(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	count := 0
	service := execution.NewService(func(caminho.Event) (any, error) {
		count++
		if count == execution.MaxEvents {
			cancel()
		}
		return struct{}{}, nil
	})
	attempt := attemptFor("enquanto verdadeiro:\n    exiba 1", challenges.TestCase{}, challenges.TestCase{})
	var saved []CaseResult
	completion, err := NewEvaluator(service).Evaluate(ctx, attempt.Source, attempt.Snapshot.TestCases, func(results []CaseResult, passed int) error { saved = results; return nil })
	if err != nil || completion.State != StateInterrupted || completion.InterruptionReason != "cancelled" || len(saved) != 2 || saved[0].Status != CaseLimitExceeded || saved[0].Error == nil || saved[0].Error.Code != "event_limit_exceeded" || saved[0].Output == "" || saved[1].Status != CaseNotRun {
		t.Fatalf("count=%d completion=%+v saved=%+v err=%v", count, completion, saved, err)
	}
}

type deadlineSignal struct{ context.Context }

func (d deadlineSignal) Err() error {
	if d.Context.Err() != nil {
		return context.DeadlineExceeded
	}
	return nil
}

func TestEvaluatorLimitAndRequestDeadline(t *testing.T) {
	base, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx := deadlineSignal{base}
	count := 0
	service := execution.NewService(func(caminho.Event) (any, error) {
		count++
		if count == execution.MaxEvents {
			cancel()
		}
		return struct{}{}, nil
	})
	db, store, challengeStore, _ := openAttemptStores(t)
	defer db.Close()
	snapshot := createSnapshot(t, challengeStore)
	attempt, err := store.Create(t.Context(), snapshot.ID, "enquanto verdadeiro:\n    exiba 1")
	if err != nil {
		t.Fatal(err)
	}
	completion, err := NewEvaluator(service).Evaluate(ctx, attempt.Source, attempt.Snapshot.TestCases, func(results []CaseResult, passed int) error {
		return store.SaveProgress(t.Context(), attempt.ID, results, passed)
	})
	if err != nil {
		t.Fatal(err)
	}
	if completion.State != StateInterrupted || completion.InterruptionReason != "cancelled" || completion.Results[0].Status != CaseLimitExceeded || completion.Results[0].Error.Code != "event_limit_exceeded" || completion.Results[1].Status != CaseNotRun {
		t.Fatalf("completion=%+v", completion)
	}
	finished, err := store.Complete(t.Context(), attempt.ID, completion)
	if err != nil || finished.Results[0].Status != CaseLimitExceeded || finished.Results[0].Output == "" || finished.InterruptionReason != "cancelled" {
		t.Fatalf("finished=%+v err=%v", finished, err)
	}
}
