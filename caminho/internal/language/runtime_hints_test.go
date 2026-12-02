package language

import (
	"context"
	"strings"
	"testing"
)

func TestRuntimeErrorsOfferRelevantGuidance(t *testing.T) {
	for _, test := range []struct {
		name, source, input, code string
	}{
		{"division", "escreva 10 / 0", "", "division_by_zero"},
		{"number input", "var idade: numero\nleia idade", "dez", "invalid_number_input"},
		{"logical input", "var resposta: logico\nleia resposta", "sim", "invalid_logical_input"},
		{"fractional interval", "para i em 1..2.5:\n    escreva i", "", "fractional_for_bound"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := Run(context.Background(), test.source, Host{Read: func(context.Context, InputRequest) (string, error) {
				return test.input, nil
			}})
			if len(result.RuntimeDiagnostics) != 1 || result.RuntimeDiagnostics[0].Hint == nil ||
				result.RuntimeDiagnostics[0].Hint.Code != test.code ||
				strings.TrimSpace(result.RuntimeDiagnostics[0].Hint.Message) == "" {
				t.Fatalf("missing guidance: %+v", result.RuntimeDiagnostics)
			}
		})
	}
}
