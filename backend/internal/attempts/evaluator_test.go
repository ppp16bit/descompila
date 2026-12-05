package attempts

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	caminho "github.com/ppp16bit/descompila/caminho"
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
	source := "var valor: numero\nleia valor\nescreva valor * 2"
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
	wrong.Source = "var valor: numero\nleia valor\nescreva valor * 3"
	completion, err = evaluator.Evaluate(t.Context(), wrong.Source, wrong.Snapshot.TestCases, nil)
	if err != nil || completion.PassedCount != 0 {
		t.Fatalf("completion=%+v err=%v", completion, err)
	}
	for _, result := range completion.Results {
		if result.Status != CaseWrongOutput {
			t.Fatalf("result=%+v", result)
		}
		if result.FirstDifference == nil || result.FirstDifference.Line != 1 || result.FirstDifference.Kind != "different" {
			t.Fatalf("wrong output has no first difference: %+v", result.FirstDifference)
		}
	}
}

func TestEvaluatorSuggestsReviewingARepeatedDecisionOnlyWithEvidence(t *testing.T) {
	evaluator := NewEvaluator(testExecutionService())
	source := "var valor: numero\nleia valor\nse valor > 10:\n    escreva \"alto\"\nsenao:\n    escreva \"baixo\""
	tests := []struct {
		name  string
		cases []challenges.TestCase
		want  bool
	}{
		{"different inputs, same decision and wrong output", []challenges.TestCase{
			{Inputs: []string{"1"}, ExpectedOutput: "alto\n"},
			{Inputs: []string{"2"}, ExpectedOutput: "baixo\n"},
		}, true},
		{"different decisions", []challenges.TestCase{
			{Inputs: []string{"1"}, ExpectedOutput: "alto\n"},
			{Inputs: []string{"20"}, ExpectedOutput: "alto\n"},
		}, false},
		{"same input", []challenges.TestCase{
			{Inputs: []string{"1"}, ExpectedOutput: "alto\n"},
			{Inputs: []string{"1"}, ExpectedOutput: "alto\n"},
		}, false},
		{"all passed", []challenges.TestCase{
			{Inputs: []string{"1"}, ExpectedOutput: "baixo\n"},
			{Inputs: []string{"2"}, ExpectedOutput: "baixo\n"},
		}, false},
		{"only line breaks differ", []challenges.TestCase{
			{Inputs: []string{"1"}, ExpectedOutput: "baixo"},
			{Inputs: []string{"2"}, ExpectedOutput: "baixo"},
		}, false},
		{"one case", []challenges.TestCase{
			{Inputs: []string{"1"}, ExpectedOutput: "alto\n"},
		}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			completion, err := evaluator.Evaluate(t.Context(), source, test.cases, nil)
			if err != nil || completion.State != StateCompleted {
				t.Fatalf("completion=%+v err=%v", completion, err)
			}
			for _, result := range completion.Results {
				if result.Status != CaseWrongOutput {
					if len(result.LogicHints) != 0 {
						t.Fatalf("hint on non-failing case: %+v", result)
					}
					continue
				}
				if test.want {
					if len(result.LogicHints) != 1 || result.LogicHints[0].Line != 3 ||
						result.LogicHints[0].Code != "same_decision_outcome" ||
						!strings.Contains(result.LogicHints[0].Message, "falso") {
						t.Fatalf("expected evidence-based hint: %+v", result.LogicHints)
					}
				} else if len(result.LogicHints) != 0 {
					t.Fatalf("unexpected hint: %+v", result.LogicHints)
				}
			}
		})
	}
}

func TestLogicHintRequiresTheConditionInEveryCaseWithoutMixedResults(t *testing.T) {
	cases := []challenges.TestCase{{Inputs: []string{"1"}}, {Inputs: []string{"2"}}}
	base := []CaseResult{{Status: CaseWrongOutput, FirstDifference: &OutputDifference{Kind: "different"}}, {Status: CasePassed}}
	for _, observations := range [][][]execution.DecisionObservation{
		{{{Line: 3, Result: true}}, {}},
		{{{Line: 3, Result: true}, {Line: 3, Result: false}}, {{Line: 3, Result: true}}},
	} {
		results := append([]CaseResult(nil), base...)
		addLogicHints(results, cases, observations)
		if len(results[0].LogicHints) != 0 {
			t.Fatalf("uncertain decision produced a hint: %+v", results[0].LogicHints)
		}
	}
}

func TestFirstOutputDifferenceKeepsLineMeaning(t *testing.T) {
	for _, test := range []struct {
		name, expected, received, kind, want, got string
		line                                      int
	}{
		{"later line", "Olá\nCerto\n", "Olá\nErrado\n", "different", "Certo", "Errado", 2},
		{"missing line", "Olá\nFim\n", "Olá\n", "missing", "Fim", "", 2},
		{"extra line", "Olá\n", "Olá\nMais\n", "extra", "", "Mais", 2},
		{"final newline", "Olá\n", "Olá", "line_break", "Olá", "Olá", 1},
		{"empty expected", "", "Mais\n", "extra", "", "Mais", 1},
		{"unicode", "😀 Árvore\n", "😀 Casa\n", "different", "😀 Árvore", "😀 Casa", 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			difference := firstOutputDifference(test.expected, test.received)
			if difference == nil || difference.Line != test.line || difference.Kind != test.kind ||
				difference.Expected != test.want || difference.Received != test.got {
				t.Fatalf("difference = %+v", difference)
			}
		})
	}
	if firstOutputDifference("igual\n", "igual\n") != nil {
		t.Fatal("matching output has a difference")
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
		{"analysis", "escreva inexistente", []challenges.TestCase{{}, {}}, CaseExecutionError, "analysis_error"},
		{"runtime", "escreva 1 / 0", []challenges.TestCase{{}}, CaseExecutionError, "execution_error"},
		{"input", "var valor: numero\nleia valor\nescreva valor", []challenges.TestCase{{Inputs: []string{}}}, CaseExecutionError, "input_exhausted"},
		{"limit", "enquanto verdadeiro:\n    escreva \"x\"", []challenges.TestCase{{}}, CaseLimitExceeded, ""},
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
	attempt := attemptFor("escreva 1", challenges.TestCase{ExpectedOutput: "1\n"})
	completion, err := evaluator.Evaluate(ctx, attempt.Source, attempt.Snapshot.TestCases, func(results []CaseResult, passed int) error {
		cancel()
		return nil
	})
	if err != nil || completion.State != StateInterrupted || completion.InterruptionReason != "cancelled" || len(completion.Results) != 1 || completion.Results[0].Status != CasePassed {
		t.Fatalf("completion=%+v err=%v", completion, err)
	}
}

type afterExecution struct {
	execution.Runner
	cancel context.CancelFunc
}

func (r afterExecution) Execute(ctx context.Context, source string, inputs []string) execution.Result {
	result := r.Runner.Execute(ctx, source, inputs)
	r.cancel()
	return result
}

func TestEvaluatorLimitAndCancellationPreserveBothCauses(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	service := afterExecution{Runner: testExecutionService(), cancel: cancel}
	attempt := attemptFor("enquanto verdadeiro:\n    escreva 1", challenges.TestCase{}, challenges.TestCase{})
	var saved []CaseResult
	completion, err := NewEvaluator(service).Evaluate(ctx, attempt.Source, attempt.Snapshot.TestCases, func(results []CaseResult, passed int) error { saved = results; return nil })
	if err != nil || completion.State != StateInterrupted || completion.InterruptionReason != "cancelled" || len(saved) != 2 || saved[0].Status != CaseLimitExceeded || saved[0].Error == nil || saved[0].Error.Code != "output_limit_exceeded" || saved[0].Output == "" || saved[1].Status != CaseNotRun {
		t.Fatalf("completion=%+v saved=%+v err=%v", completion, saved, err)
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
	service := afterExecution{Runner: testExecutionService(), cancel: cancel}
	db, store, challengeStore, _ := openAttemptStores(t)
	defer db.Close()
	snapshot := createSnapshot(t, challengeStore)
	attempt, err := store.Create(t.Context(), snapshot.ID, "enquanto verdadeiro:\n    escreva 1")
	if err != nil {
		t.Fatal(err)
	}
	completion, err := NewEvaluator(service).Evaluate(ctx, attempt.Source, attempt.Snapshot.TestCases, func(results []CaseResult, passed int) error {
		return store.SaveProgress(t.Context(), attempt.ID, results, passed)
	})
	if err != nil {
		t.Fatal(err)
	}
	if completion.State != StateInterrupted || completion.InterruptionReason != "cancelled" || completion.Results[0].Status != CaseLimitExceeded || completion.Results[0].Error.Code != "output_limit_exceeded" || completion.Results[1].Status != CaseNotRun {
		t.Fatalf("completion=%+v", completion)
	}
	finished, err := store.Complete(t.Context(), attempt.ID, completion)
	if err != nil || finished.Results[0].Status != CaseLimitExceeded || finished.Results[0].Output == "" || finished.InterruptionReason != "cancelled" {
		t.Fatalf("finished=%+v err=%v", finished, err)
	}
}
