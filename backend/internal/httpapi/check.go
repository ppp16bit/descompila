package httpapi

import (
	"errors"
	"net/http"

	"github.com/ppp16bit/descompila/backend/internal/execution"
	caminho "github.com/ppp16bit/descompila/caminho"
)

type diagnosticHintDTO struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Example string `json:"example,omitempty"`
}

type sourceDiagnosticDTO struct {
	diagnosticDTO
	Hint *diagnosticHintDTO `json:"hint,omitempty"`
}

func (s *Server) checkSource(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !acceptsJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie application/json.")
		return
	}
	var request struct {
		Source *string `json:"source"`
	}
	if err := decodeSingleJSON(http.MaxBytesReader(w, r.Body, MaxRequestBytes), &request); err != nil {
		writeDecodeError(w, err)
		return
	}
	if request.Source == nil {
		writeError(w, http.StatusBadRequest, "missing_source", "O campo 'source' é obrigatório e deve ser texto.")
		return
	}
	if len(*request.Source) > execution.MaxSourceBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "source_too_large", "O código excede o limite de 65536 bytes.")
		return
	}
	body, err := s.checks.analyze(r.Context(), *request.Source)
	if errors.Is(err, errSourceCheckBusy) {
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusServiceUnavailable, "check_busy", "A análise do código está ocupada. Tente novamente em instantes.")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "check_unavailable", "A análise do código está indisponível.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(body)
}

func sourceDiagnostics(source []caminho.SourceDiagnostic) []sourceDiagnosticDTO {
	result := make([]sourceDiagnosticDTO, len(source))
	for index, issue := range source {
		result[index].diagnosticDTO = diagnosticDTO{Message: issue.Message, Line: issue.Line, Column: issue.Column}
		if hint := issue.Hint; hint != nil {
			result[index].Hint = &diagnosticHintDTO{Code: hint.Code, Message: hint.Message, Example: hint.Example}
		}
	}
	return result
}
