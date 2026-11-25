package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	caminho "github.com/ppp16bit/descompila/caminho"
	"github.com/ppp16bit/descompila/backend/internal/execution"
)

type positionDTO struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}
type diagnosticDTO struct {
	Message string `json:"message"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
}
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type executeResponse struct {
	Output               string          `json:"output"`
	LexicalDiagnostics   []diagnosticDTO `json:"lexicalDiagnostics"`
	SyntacticDiagnostics []diagnosticDTO `json:"syntacticDiagnostics"`
	SemanticDiagnostics  []diagnosticDTO `json:"semanticDiagnostics"`
	RuntimeDiagnostics   []diagnosticDTO `json:"runtimeDiagnostics"`
	Events               []any           `json:"events"`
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
		Output: result.Output, Events: result.Events,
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
		return &apiError{Code: string(execution.ErrorStepLimit), Message: "A execução atingiu o limite de passos."}
	case execution.ErrorTextLimit:
		return &apiError{Code: string(execution.ErrorTextLimit), Message: "A execução atingiu o limite de tamanho do texto."}
	case execution.ErrorUnavailable:
		return &apiError{Code: string(execution.ErrorUnavailable), Message: "O executor está indisponível. Tente novamente em instantes."}
	case execution.ErrorCancelled:
		return &apiError{Code: string(execution.ErrorCancelled), Message: "A execução foi cancelada ou excedeu o prazo de 2 segundos."}
	case execution.ErrorInputExhausted:
		return &apiError{Code: string(execution.ErrorInputExhausted), Message: "O programa tentou executar 'leia', mas não há outra entrada fornecida."}
	case execution.ErrorExecution:
		return &apiError{Code: string(execution.ErrorExecution), Message: "Falha ao executar o programa."}
	default:
		return nil
	}
}

func diagnostics(source []caminho.Diagnostic) []diagnosticDTO {
	result := make([]diagnosticDTO, 0, len(source))
	for _, diagnostic := range source {
		result = append(result, diagnosticDTO{Message: diagnostic.Message, Line: diagnostic.Line, Column: diagnostic.Column})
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
