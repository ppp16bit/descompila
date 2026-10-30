package execution

import (
	"context"
	"errors"

	caminho "github.com/ppp16bit/tcc-project"
)

type ErrorCode string

const (
	ErrorOutputLimit    ErrorCode = "output_limit_exceeded"
	ErrorEventLimit     ErrorCode = "event_limit_exceeded"
	ErrorCancelled      ErrorCode = "cancelled"
	ErrorInputExhausted ErrorCode = "input_exhausted"
	ErrorExecution      ErrorCode = "execution_error"
)

type Result struct {
	Output          string
	Events          []any
	Language        caminho.ExecutionResult
	InputsConsumed  int
	InputsRemaining int
}

type Service struct{ mapEvent EventMapper }

func NewService(mapper EventMapper) *Service { return &Service{mapEvent: mapper} }

func (s *Service) Execute(ctx context.Context, source string, inputs []string) Result {
	collector := newExecutionCollector(s.mapEvent)
	input := newInputProvider(inputs)
	languageResult := caminho.Run(ctx, source, caminho.Host{
		Read:  func(ctx context.Context, _ caminho.InputRequest) (string, error) { return input.read(ctx) },
		Write: func(_ context.Context, chunk string) error { return collector.write(chunk) },
		Emit:  func(_ context.Context, event caminho.Event) error { return collector.emit(event) },
	})
	return Result{
		Output: collector.output.String(), Events: collector.events, Language: languageResult,
		InputsConsumed: input.consumedCount(), InputsRemaining: input.remainingCount(),
	}
}

func ClassifyError(result caminho.ExecutionResult) ErrorCode {
	switch {
	case errors.Is(result.Err, errOutputLimit):
		return ErrorOutputLimit
	case errors.Is(result.Err, errEventLimit):
		return ErrorEventLimit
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
