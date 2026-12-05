package execution

import (
	"context"
	"errors"
	"time"

	caminho "github.com/ppp16bit/descompila/caminho"
)

type ErrorCode string

const RunTimeout = 2 * time.Second

const (
	ErrorOutputLimit    ErrorCode = "output_limit_exceeded"
	ErrorEventLimit     ErrorCode = "event_limit_exceeded"
	ErrorCancelled      ErrorCode = "cancelled"
	ErrorInputExhausted ErrorCode = "input_exhausted"
	ErrorExecution      ErrorCode = "execution_error"
	ErrorStepLimit      ErrorCode = "step_limit_exceeded"
	ErrorTextLimit      ErrorCode = "text_limit_exceeded"
	ErrorUnavailable    ErrorCode = "execution_unavailable"
)

var (
	errExecution   = errors.New("falha interna na execução")
	errUnavailable = errors.New("executor indisponível")
)

type Result struct {
	Output          string
	Events          []any
	TraceTruncated  bool
	Decisions       []DecisionObservation
	Language        caminho.ExecutionResult
	InputsConsumed  int
	InputsRemaining int
}

// DecisionObservation keeps the outcome needed for challenge feedback without
// coupling the evaluator to the HTTP representation of execution events.
type DecisionObservation struct {
	Line   int  `json:"line"`
	Column int  `json:"column"`
	Result bool `json:"result"`
}

type traceMode string

const (
	traceDefault   traceMode = ""
	traceDisabled  traceMode = "disabled"
	traceDecisions traceMode = "decisions"
)

type traceModeKey struct{}

// WithoutTrace skips pedagogical event collection for this execution.
func WithoutTrace(ctx context.Context) context.Context {
	return context.WithValue(ctx, traceModeKey{}, traceDisabled)
}

// WithDecisionObservations keeps only the bounded decision evidence used to
// produce challenge hints.
func WithDecisionObservations(ctx context.Context) context.Context {
	return context.WithValue(ctx, traceModeKey{}, traceDecisions)
}

func traceModeFromContext(ctx context.Context) traceMode {
	mode, _ := ctx.Value(traceModeKey{}).(traceMode)
	return mode
}

type Service struct{ mapEvent EventMapper }

type Runner interface {
	Execute(context.Context, string, []string) Result
}

type SourceChecker interface {
	Check(context.Context, string) (caminho.SourceDiagnostics, error)
}

func NewService(mapper EventMapper) *Service { return &Service{mapEvent: mapper} }

func (s *Service) Check(ctx context.Context, source string) (result caminho.SourceDiagnostics, err error) {
	if err := ctx.Err(); err != nil {
		return result, err
	}
	defer func() {
		if recover() != nil {
			result, err = caminho.SourceDiagnostics{}, errExecution
		}
	}()
	result = caminho.Check(source)
	const maxDiagnosticsPerStage = 100
	result.LexicalDiagnostics = result.LexicalDiagnostics[:min(len(result.LexicalDiagnostics), maxDiagnosticsPerStage)]
	result.SyntacticDiagnostics = result.SyntacticDiagnostics[:min(len(result.SyntacticDiagnostics), maxDiagnosticsPerStage)]
	result.SemanticDiagnostics = result.SemanticDiagnostics[:min(len(result.SemanticDiagnostics), maxDiagnosticsPerStage)]
	return result, ctx.Err()
}

func (s *Service) Execute(ctx context.Context, source string, inputs []string) (result Result) {
	defer func() {
		if recover() != nil {
			result = failedResult(errExecution, inputs)
		}
	}()
	collector := newExecutionCollector(s.mapEvent)
	var emit func(context.Context, caminho.Event) error
	switch traceModeFromContext(ctx) {
	case traceDefault:
		emit = func(_ context.Context, event caminho.Event) error { return collector.emit(event) }
	case traceDecisions:
		emit = func(_ context.Context, event caminho.Event) error {
			collector.observe(event)
			return nil
		}
	}
	input := newInputProvider(inputs)
	languageResult := caminho.Run(ctx, source, caminho.Host{
		Read:         func(ctx context.Context, _ caminho.InputRequest) (string, error) { return input.read(ctx) },
		Write:        func(_ context.Context, chunk string) error { return collector.write(chunk) },
		Emit:         emit,
		MaxSteps:     MaxSteps,
		MaxTextBytes: MaxTextBytes,
	})
	return Result{
		Output: collector.output.String(), Events: collector.events, TraceTruncated: collector.traceTruncated, Decisions: collector.decisions, Language: languageResult,
		InputsConsumed: input.consumedCount(), InputsRemaining: input.remainingCount(),
	}
}

func failedResult(err error, inputs []string) Result {
	return Result{
		Events: []any{}, InputsRemaining: len(inputs),
		Language: caminho.ExecutionResult{
			Err: err, Cancelled: errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded),
		},
	}
}

func ClassifyError(result caminho.ExecutionResult) ErrorCode {
	switch {
	case errors.Is(result.Err, errOutputLimit):
		return ErrorOutputLimit
	case errors.Is(result.Err, errEventLimit):
		return ErrorEventLimit
	case errors.Is(result.Err, caminho.ErrStepLimit):
		return ErrorStepLimit
	case errors.Is(result.Err, caminho.ErrTextLimit):
		return ErrorTextLimit
	case errors.Is(result.Err, errUnavailable):
		return ErrorUnavailable
	case result.Cancelled || errors.Is(result.Err, context.Canceled) || errors.Is(result.Err, context.DeadlineExceeded):
		return ErrorCancelled
	case errors.Is(result.Err, errInputExhausted):
		return ErrorInputExhausted
	case result.Err != nil:
		return ErrorExecution
	default:
		return ""
	}
}
