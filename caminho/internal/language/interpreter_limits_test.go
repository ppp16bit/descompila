package language

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestHostCanLimitStepsInAnOtherwiseValidProgram(t *testing.T) {
	source := "para i em 1..3:\n    escreva i\n"
	var output strings.Builder
	write := func(_ context.Context, chunk string) error {
		output.WriteString(chunk)
		return nil
	}
	limited := Run(t.Context(), source, Host{Write: write, MaxSteps: 4})
	if !errors.Is(limited.Err, ErrStepLimit) || limited.Succeeded() {
		t.Fatalf("limited result = %#v", limited)
	}
	output.Reset()
	unlimited := Run(t.Context(), source, Host{Write: write})
	if !unlimited.Succeeded() || output.String() != "1\n2\n3\n" {
		t.Fatalf("CLI-compatible result = %#v", unlimited)
	}
}

func TestHostLimitsInterpolatedTextBeforeWriting(t *testing.T) {
	result := Run(t.Context(), "var nome = \"Ana\"\nescreva \"Olá, $nome\"\n", Host{
		MaxTextBytes: 6,
		Write: func(context.Context, string) error {
			t.Fatal("over-limit text was written")
			return nil
		},
	})
	if !errors.Is(result.Err, ErrTextLimit) || result.Succeeded() {
		t.Fatalf("limited text result = %#v", result)
	}
}
