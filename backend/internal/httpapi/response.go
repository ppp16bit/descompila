package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/execution"
	caminho "github.com/ppp16bit/descompila/caminho"
)

type positionDTO struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}
type diagnosticDTO struct {
	Message string             `json:"message"`
	Line    int                `json:"line"`
	Column  int                `json:"column"`
	Hint    *diagnosticHintDTO `json:"hint,omitempty"`
}
type apiError struct {
	Code    string             `json:"code"`
	Message string             `json:"message"`
	Hint    *diagnosticHintDTO `json:"hint,omitempty"`
}

type executeResponse struct {
	Output               string          `json:"output"`
	LexicalDiagnostics   []diagnosticDTO `json:"lexicalDiagnostics"`
	SyntacticDiagnostics []diagnosticDTO `json:"syntacticDiagnostics"`
	SemanticDiagnostics  []diagnosticDTO `json:"semanticDiagnostics"`
	RuntimeDiagnostics   []diagnosticDTO `json:"runtimeDiagnostics"`
	Events               []any           `json:"events"`
	TraceTruncated       bool            `json:"traceTruncated,omitempty"`
	Started              bool            `json:"started"`
	Succeeded            bool            `json:"succeeded"`
	Cancelled            bool            `json:"cancelled"`
	InputsConsumed       int             `json:"inputsConsumed"`
	InputsRemaining      int             `json:"inputsRemaining"`
	Error                *apiError       `json:"error,omitempty"`
}

func executionResponse(result execution.Result) executeResponse {
	language := result.Language
	return executeResponse{
		Output: result.Output, Events: result.Events, TraceTruncated: result.TraceTruncated,
		LexicalDiagnostics: diagnostics(language.LexicalDiagnostics), SyntacticDiagnostics: diagnostics(language.SyntacticDiagnostics),
		SemanticDiagnostics: diagnostics(language.SemanticDiagnostics), RuntimeDiagnostics: diagnostics(language.RuntimeDiagnostics),
		Started: language.Started, Succeeded: language.Succeeded(), Cancelled: language.Cancelled,
		InputsConsumed: result.InputsConsumed, InputsRemaining: result.InputsRemaining, Error: executionError(language),
	}
}

func executionError(result caminho.ExecutionResult) *apiError {
	switch execution.ClassifyError(result) {
	case execution.ErrorOutputLimit:
		return &apiError{Code: string(execution.ErrorOutputLimit), Message: "A execução atingiu o limite de 65536 bytes de saída."}
	case execution.ErrorEventLimit:
		return &apiError{Code: string(execution.ErrorEventLimit), Message: "A execução atingiu o limite de 2048 eventos ou 262144 bytes de eventos."}
	case execution.ErrorStepLimit:
		return &apiError{Code: string(execution.ErrorStepLimit), Message: "O programa repetiu comandos muitas vezes e a execução foi interrompida.", Hint: &diagnosticHintDTO{Code: "step_limit_exceeded", Message: "Confira se a condição do laço pode deixar de ser verdadeira. Você também pode usar pare para encerrar a repetição quando chegar ao resultado desejado.", Example: "var contador = 0\nenquanto contador < 3:\n    contador = contador + 1"}}
	case execution.ErrorTextLimit:
		return &apiError{Code: string(execution.ErrorTextLimit), Message: "A execução atingiu o limite de tamanho do texto."}
	case execution.ErrorUnavailable:
		return &apiError{Code: string(execution.ErrorUnavailable), Message: "O executor está indisponível. Tente novamente em instantes."}
	case execution.ErrorCancelled:
		return &apiError{Code: string(execution.ErrorCancelled), Message: "A execução foi cancelada ou excedeu o prazo de 2 segundos."}
	case execution.ErrorInputExhausted:
		return &apiError{Code: string(execution.ErrorInputExhausted), Message: "Faltou um valor para o comando leia.", Hint: &diagnosticHintDTO{Code: "missing_input", Message: "No Console, forneça o próximo valor para leia ou prepare as entradas antes de executar novamente.", Example: "var idade: numero\nleia idade\nescreva idade"}}
	case execution.ErrorExecution:
		return &apiError{Code: string(execution.ErrorExecution), Message: "Falha ao executar o programa."}
	default:
		return nil
	}
}

func diagnostics(source []caminho.Diagnostic) []diagnosticDTO {
	result := make([]diagnosticDTO, 0, len(source))
	for _, diagnostic := range source {
		item := diagnosticDTO{Message: diagnostic.Message, Line: diagnostic.Line, Column: diagnostic.Column}
		if hint := diagnostic.Hint; hint != nil {
			item.Hint = &diagnosticHintDTO{Code: hint.Code, Message: hint.Message, Example: hint.Example}
		}
		result = append(result, item)
	}
	return result
}

type requestValidationError struct {
	status  int
	code    string
	message string
}

func decodeInputs(raw json.RawMessage) ([]string, *requestValidationError) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, invalidInputsError()
	}
	var elements []*string
	if err := json.Unmarshal(raw, &elements); err != nil || elements == nil {
		return nil, invalidInputsError()
	}
	inputs := make([]string, len(elements))
	for i, element := range elements {
		if element == nil {
			return nil, invalidInputsError()
		}
		inputs[i] = *element
	}
	if err := execution.ValidateInputs(inputs); err != nil {
		var limit *execution.InputLimitError
		if errors.As(err, &limit) {
			return nil, &requestValidationError{status: http.StatusRequestEntityTooLarge, code: limit.Code, message: limit.Message}
		}
		return nil, &requestValidationError{status: http.StatusInternalServerError, code: "internal_error", message: "Não foi possível validar as entradas."}
	}
	return inputs, nil
}

func invalidInputsError() *requestValidationError {
	return &requestValidationError{status: http.StatusBadRequest, code: "invalid_inputs", message: "O campo 'inputs', quando presente, deve ser um array de strings e não pode ser null."}
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", fmt.Sprintf("A requisição excede o limite de %d bytes.", tooLarge.Limit))
		return
	}
	writeError(w, http.StatusBadRequest, "invalid_json", "Envie um objeto JSON válido com os campos esperados.")
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, apiError{Code: code, Message: message})
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func formatResponseTime(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }

func writeInternalError(w http.ResponseWriter) {
	writeError(w, http.StatusInternalServerError, "internal_error", "Não foi possível concluir a operação.")
}

func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "O método HTTP não é permitido nesta rota.")
}
