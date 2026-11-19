package execution

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	caminho "github.com/ppp16bit/tcc-project"
)

func TestStoredResultsRoundTripPublicSemanticsAndOrderedEvents(t *testing.T) {
	for _, cause := range []error{nil, errOutputLimit, errEventLimit, errInputExhausted, errors.New("private host details")} {
		value := &Result{Output: " parcial á\n", InputsConsumed: 2, InputsRemaining: 1,
			Events: []any{map[string]any{"category": "first", "data": map[string]any{"large": json.Number("9007199254740993")}}, map[string]any{"category": "second"}},
			Language: caminho.ExecutionResult{Started: true, Err: cause,
				LexicalDiagnostics:   []caminho.Diagnostic{{Message: "léxico", Line: 2, Column: 3}},
				SyntacticDiagnostics: []caminho.Diagnostic{{Message: "sintático", Line: 3, Column: 4}},
				SemanticDiagnostics:  []caminho.Diagnostic{{Message: "semântico", Line: 4, Column: 5}},
				RuntimeDiagnostics:   []caminho.Diagnostic{{Message: "execução", Line: 5, Column: 6}}}}
		encoded, events, err := EncodeResult(value)
		if err != nil || strings.Contains(string(encoded), "private host details") {
			t.Fatal("raw host error was persisted", string(encoded), err)
		}
		read, err := DecodeResult(encoded, events)
		if err != nil || read.Output != value.Output || read.InputsConsumed != 2 || read.InputsRemaining != 1 || ClassifyError(read.Language) != ClassifyError(value.Language) || read.Language.Succeeded() != value.Language.Succeeded() {
			t.Fatal(read, err)
		}
		before, _ := json.Marshal(value.Events)
		after, _ := json.Marshal(read.Events)
		if string(before) != string(after) || len(read.Language.LexicalDiagnostics) != 1 || len(read.Language.SyntacticDiagnostics) != 1 || len(read.Language.SemanticDiagnostics) != 1 || len(read.Language.RuntimeDiagnostics) != 1 {
			t.Fatal("projection or diagnostics changed", string(after))
		}
	}
	cancelled := &Result{Language: caminho.ExecutionResult{Started: true, Cancelled: true}}
	encoded, events, _ := EncodeResult(cancelled)
	read, err := DecodeResult(encoded, events)
	if err != nil || !read.Language.Cancelled || ClassifyError(read.Language) != ErrorCancelled || read.Language.Succeeded() {
		t.Fatal(read, err)
	}
	for _, encoded := range []string{`{"version":2}`, `{"version":1,"errorCode":"unknown"}`, `{`} {
		if _, err := DecodeResult([]byte(encoded), nil); err == nil {
			t.Fatal("unsupported result accepted", encoded)
		}
	}
	if _, _, err := EncodeResult(&Result{Events: []any{make(chan struct{})}}); err == nil {
		t.Fatal("unsupported event persisted")
	}
}
