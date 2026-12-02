package httpapi

import (
	"testing"

	caminho "github.com/ppp16bit/descompila/caminho"
)

func TestStepLimitHasStudentGuidance(t *testing.T) {
	err := executionError(caminho.ExecutionResult{Err: caminho.ErrStepLimit})
	if err == nil || err.Hint == nil || err.Hint.Code != "step_limit_exceeded" || err.Hint.Message == "" {
		t.Fatalf("missing step limit guidance: %+v", err)
	}
}
