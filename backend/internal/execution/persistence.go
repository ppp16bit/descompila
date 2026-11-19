package execution

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	caminho "github.com/ppp16bit/tcc-project"
)

// StoredResult is versioned independently of Go error implementations. Event
// projections are stored separately, in their original order. No host error
// message, callback, AST or interpreter internals are persisted.
type StoredResult struct {
	Version              int                  `json:"version"`
	Output               string               `json:"output"`
	LexicalDiagnostics   []caminho.Diagnostic `json:"lexicalDiagnostics"`
	SyntacticDiagnostics []caminho.Diagnostic `json:"syntacticDiagnostics"`
	SemanticDiagnostics  []caminho.Diagnostic `json:"semanticDiagnostics"`
	RuntimeDiagnostics   []caminho.Diagnostic `json:"runtimeDiagnostics"`
	Started              bool                 `json:"started"`
	Cancelled            bool                 `json:"cancelled"`
	ErrorCode            ErrorCode            `json:"errorCode,omitempty"`
	InputsConsumed       int                  `json:"inputsConsumed"`
	InputsRemaining      int                  `json:"inputsRemaining"`
}

func EncodeResult(result *Result) ([]byte, [][]byte, error) {
	if result == nil {
		return nil, nil, errors.New("resultado ausente")
	}
	stored := StoredResult{Version: 1, Output: result.Output,
		LexicalDiagnostics: result.Language.LexicalDiagnostics, SyntacticDiagnostics: result.Language.SyntacticDiagnostics,
		SemanticDiagnostics: result.Language.SemanticDiagnostics, RuntimeDiagnostics: result.Language.RuntimeDiagnostics,
		Started: result.Language.Started, Cancelled: result.Language.Cancelled, ErrorCode: ClassifyError(result.Language),
		InputsConsumed: result.InputsConsumed, InputsRemaining: result.InputsRemaining}
	encoded, err := json.Marshal(stored)
	if err != nil {
		return nil, nil, err
	}
	events := make([][]byte, len(result.Events))
	for i, event := range result.Events {
		events[i], err = json.Marshal(event)
		if err != nil {
			return nil, nil, fmt.Errorf("codificar evento %d: %w", i, err)
		}
	}
	return encoded, events, nil
}

func DecodeResult(encoded []byte, events [][]byte) (*Result, error) {
	var stored StoredResult
	if err := json.Unmarshal(encoded, &stored); err != nil {
		return nil, err
	}
	if stored.Version != 1 {
		return nil, errors.New("versão de resultado não suportada")
	}
	var cause error
	switch stored.ErrorCode {
	case "":
	case ErrorOutputLimit:
		cause = errOutputLimit
	case ErrorEventLimit:
		cause = errEventLimit
	case ErrorInputExhausted:
		cause = errInputExhausted
	case ErrorCancelled:
		cause = context.Canceled
	case ErrorExecution:
		cause = errors.New("falha de execução armazenada")
	default:
		return nil, errors.New("código de erro armazenado não suportado")
	}
	result := &Result{Output: stored.Output, InputsConsumed: stored.InputsConsumed, InputsRemaining: stored.InputsRemaining,
		Events: make([]any, 0, len(events)), Language: caminho.ExecutionResult{
			LexicalDiagnostics: stored.LexicalDiagnostics, SyntacticDiagnostics: stored.SyntacticDiagnostics,
			SemanticDiagnostics: stored.SemanticDiagnostics, RuntimeDiagnostics: stored.RuntimeDiagnostics,
			Started: stored.Started, Cancelled: stored.Cancelled, Err: cause}}
	for _, event := range events {
		var value any
		decoder := json.NewDecoder(bytes.NewReader(event))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		result.Events = append(result.Events, value)
	}
	return result, nil
}
