package execution

import (
	"context"
	"errors"
	"fmt"
)

const (
	MaxSourceBytes     = 64 << 10
	MaxInputs          = 256
	MaxInputBytes      = 4 << 10
	MaxTotalInputBytes = 64 << 10
)

var errInputExhausted = errors.New("entradas previamente fornecidas esgotadas")

type InputLimitError struct {
	Code    string
	Message string
}

func (e *InputLimitError) Error() string { return e.Message }

func ValidateInputs(inputs []string) error {
	if len(inputs) > MaxInputs {
		return &InputLimitError{Code: "too_many_inputs", Message: fmt.Sprintf("A requisição excede o limite de %d entradas.", MaxInputs)}
	}
	total := 0
	for _, input := range inputs {
		if len(input) > MaxInputBytes {
			return &InputLimitError{Code: "input_too_large", Message: fmt.Sprintf("Uma entrada excede o limite de %d bytes.", MaxInputBytes)}
		}
		total += len(input)
		if total > MaxTotalInputBytes {
			return &InputLimitError{Code: "inputs_too_large", Message: fmt.Sprintf("As entradas excedem o limite total de %d bytes.", MaxTotalInputBytes)}
		}
	}
	return nil
}

type inputProvider struct {
	values   []string
	consumed int
}

func newInputProvider(values []string) *inputProvider { return &inputProvider{values: values} }

func (p *inputProvider) read(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if p.consumed >= len(p.values) {
		return "", errInputExhausted
	}
	value := p.values[p.consumed]
	p.consumed++
	return value, nil
}

func (p *inputProvider) consumedCount() int  { return p.consumed }
func (p *inputProvider) remainingCount() int { return len(p.values) - p.consumed }
