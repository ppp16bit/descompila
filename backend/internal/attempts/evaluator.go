package attempts

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	caminho "github.com/ppp16bit/descompila/caminho"
)

const (
	CaseTimeout       = execution.RunTimeout
	EvaluationTimeout = 10 * time.Second
)

type Evaluator struct {
	execution       execution.Runner
	caseTimeout     time.Duration
	evaluationLimit time.Duration
}

func NewEvaluator(service execution.Runner) *Evaluator {
	return &Evaluator{execution: service, caseTimeout: CaseTimeout, evaluationLimit: EvaluationTimeout}
}

type ProgressFunc func([]CaseResult, int) error

func (e *Evaluator) Evaluate(ctx context.Context, source string, cases []challenges.TestCase, save ProgressFunc) (Completion, error) {
	totalContext, cancelTotal := context.WithTimeout(ctx, e.evaluationLimit)
	defer cancelTotal()
	results := make([]CaseResult, 0, len(cases))
	decisions := make([][]execution.DecisionObservation, len(cases))
	passed := 0
	stopReason := ""
	for index, testCase := range cases {
		if err := totalContext.Err(); err != nil {
			stopReason = interruptionReason(ctx, err)
			appendNotRun(&results, index, len(cases), stopReason)
			if err := saveProgress(save, results, passed); err != nil {
				return Completion{State: StateInterrupted, Results: results, PassedCount: passed, InterruptionReason: "persistence_error"}, err
			}
			break
		}
		caseContext, cancelCase := context.WithTimeout(totalContext, e.caseTimeout)
		if testCase.Hidden {
			caseContext = execution.WithoutTrace(caseContext)
		} else {
			caseContext = execution.WithDecisionObservations(caseContext)
		}
		executionResult := e.execution.Execute(caseContext, source, testCase.Inputs)
		caseErr := caseContext.Err()
		cancelCase()
		code := execution.ClassifyError(executionResult.Language)
		limitReached := code == execution.ErrorOutputLimit || code == execution.ErrorEventLimit ||
			code == execution.ErrorStepLimit || code == execution.ErrorTextLimit
		if code == execution.ErrorUnavailable && totalContext.Err() == nil {
			stopReason = string(code)
			appendNotRun(&results, index, len(cases), stopReason)
			if err := saveProgress(save, results, passed); err != nil {
				return Completion{State: StateInterrupted, Results: results, PassedCount: passed, InterruptionReason: "persistence_error"}, err
			}
			break
		}
		result := mapCaseResult(index, executionResult)
		if totalContext.Err() != nil {
			if limitReached {
				classifyCase(&result, executionResult, testCase.ExpectedOutput)
			} else {
				result.Status = CaseCancelled
				result.Error = &PublicError{Code: interruptionReason(ctx, totalContext.Err()), Message: "A avaliação foi interrompida antes de concluir todos os casos."}
			}
			results = append(results, result)
			stopReason = interruptionReason(ctx, totalContext.Err())
			appendNotRun(&results, index+1, len(cases), stopReason)
			if err := saveProgress(save, results, passed); err != nil {
				return Completion{State: StateInterrupted, Results: results, PassedCount: passed, InterruptionReason: "persistence_error"}, err
			}
			break
		}
		if errors.Is(caseErr, context.DeadlineExceeded) && !limitReached {
			result.Status = CaseCancelled
			result.Error = &PublicError{Code: "case_timeout", Message: "O caso excedeu o prazo de 2 segundos."}
		} else if hasAnalysisDiagnostics(executionResult.Language) {
			result.Status = CaseExecutionError
			result.Error = &PublicError{Code: "analysis_error", Message: "O código possui diagnóstico de análise; os casos seguintes não foram executados."}
			results = append(results, result)
			appendNotRun(&results, index+1, len(cases), "analysis_error")
			if err := saveProgress(save, results, passed); err != nil {
				return Completion{State: StateInterrupted, Results: results, PassedCount: passed, InterruptionReason: "persistence_error"}, err
			}
			break
		} else {
			classifyCase(&result, executionResult, testCase.ExpectedOutput)
		}
		if result.Status == CasePassed {
			passed++
		}
		if result.Status == CasePassed || result.Status == CaseWrongOutput {
			decisions[index] = executionResult.Decisions
		}
		results = append(results, result)
		if err := saveProgress(save, results, passed); err != nil {
			return Completion{State: StateInterrupted, Results: results, PassedCount: passed, InterruptionReason: "persistence_error"}, err
		}
	}
	state := StateCompleted
	if stopReason == "" && totalContext.Err() != nil {
		stopReason = interruptionReason(ctx, totalContext.Err())
	}
	if stopReason != "" {
		state = StateInterrupted
	} else {
		addLogicHints(results, cases, decisions)
	}
	return Completion{State: state, Results: results, PassedCount: passed, InterruptionReason: stopReason}, nil
}

func saveProgress(save ProgressFunc, results []CaseResult, passed int) error {
	if save == nil {
		return nil
	}
	cloned := append([]CaseResult(nil), results...)
	return save(cloned, passed)
}

func mapCaseResult(index int, result execution.Result) CaseResult {
	language := result.Language
	return CaseResult{Index: index, Output: result.Output,
		LexicalDiagnostics: mapDiagnostics(language.LexicalDiagnostics), SyntacticDiagnostics: mapDiagnostics(language.SyntacticDiagnostics),
		SemanticDiagnostics: mapDiagnostics(language.SemanticDiagnostics), RuntimeDiagnostics: mapDiagnostics(language.RuntimeDiagnostics),
		Started: language.Started, Succeeded: language.Succeeded(), Cancelled: language.Cancelled,
		InputsConsumed: result.InputsConsumed, InputsRemaining: result.InputsRemaining}
}

func classifyCase(result *CaseResult, executionResult execution.Result, expected string) {
	code := execution.ClassifyError(executionResult.Language)
	switch code {
	case execution.ErrorOutputLimit, execution.ErrorEventLimit, execution.ErrorStepLimit, execution.ErrorTextLimit:
		result.Status = CaseLimitExceeded
		result.Error = &PublicError{Code: string(code), Message: "O caso atingiu uma cota de execução."}
	case execution.ErrorCancelled:
		result.Status = CaseCancelled
		result.Error = &PublicError{Code: "cancelled", Message: "A execução do caso foi cancelada."}
	case execution.ErrorInputExhausted:
		result.Status = CaseExecutionError
		result.Error = &PublicError{Code: string(execution.ErrorInputExhausted), Message: "Faltaram entradas para concluir o caso."}
	case execution.ErrorExecution:
		result.Status = CaseExecutionError
		result.Error = &PublicError{Code: string(execution.ErrorExecution), Message: "O caso terminou com erro de execução."}
	default:
		if !executionResult.Language.Succeeded() {
			result.Status = CaseExecutionError
			result.Error = &PublicError{Code: "execution_error", Message: "O caso não terminou com sucesso."}
		} else if executionResult.Output != expected {
			result.Status = CaseWrongOutput
			result.FirstDifference = firstOutputDifference(expected, executionResult.Output)
		} else {
			result.Status = CasePassed
		}
	}
}

func firstOutputDifference(expected, received string) *OutputDifference {
	if expected == received {
		return nil
	}
	wantLines := strings.SplitAfter(expected, "\n")
	gotLines := strings.SplitAfter(received, "\n")
	for index := 0; index < max(len(wantLines), len(gotLines)); index++ {
		var want, got string
		if index < len(wantLines) {
			want = wantLines[index]
		}
		if index < len(gotLines) {
			got = gotLines[index]
		}
		if want == got {
			continue
		}
		difference := &OutputDifference{Line: index + 1, Expected: outputLinePreview(want), Received: outputLinePreview(got), Kind: "different"}
		switch {
		case index >= len(gotLines) || got == "" && want != "":
			difference.Kind = "missing"
		case index >= len(wantLines) || want == "" && got != "":
			difference.Kind = "extra"
		case strings.TrimSuffix(want, "\n") == strings.TrimSuffix(got, "\n"):
			difference.Kind = "line_break"
		}
		return difference
	}
	return nil
}

func outputLinePreview(line string) string {
	line = strings.TrimSuffix(line, "\n")
	const maxRunes = 120
	characters := []rune(line)
	if len(characters) > maxRunes {
		return string(characters[:maxRunes]) + "…"
	}
	return line
}

func appendNotRun(results *[]CaseResult, start, total int, reason string) {
	for index := start; index < total; index++ {
		*results = append(*results, CaseResult{Index: index, Status: CaseNotRun,
			LexicalDiagnostics: []Diagnostic{}, SyntacticDiagnostics: []Diagnostic{},
			SemanticDiagnostics: []Diagnostic{}, RuntimeDiagnostics: []Diagnostic{},
			Error: &PublicError{Code: reason, Message: "O caso não foi executado porque a avaliação foi interrompida."}})
	}
}

func hasAnalysisDiagnostics(result caminho.ExecutionResult) bool {
	return len(result.LexicalDiagnostics) > 0 || len(result.SyntacticDiagnostics) > 0 || len(result.SemanticDiagnostics) > 0
}

func mapDiagnostics(source []caminho.Diagnostic) []Diagnostic {
	result := make([]Diagnostic, 0, len(source))
	for _, diagnostic := range source {
		result = append(result, Diagnostic{Message: diagnostic.Message, Line: diagnostic.Line, Column: diagnostic.Column})
	}
	return result
}

func interruptionReason(requestContext context.Context, evaluationError error) string {
	if requestContext.Err() != nil || errors.Is(evaluationError, context.Canceled) {
		return "cancelled"
	}
	return "evaluation_timeout"
}
