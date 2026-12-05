package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"unicode/utf8"

	"github.com/ppp16bit/descompila/backend/internal/execution"
)

type executeRequest struct {
	Source *string         `json:"source"`
	Inputs json.RawMessage `json:"inputs"`
	Trace  *bool           `json:"trace"`
}

func (s *Server) execute(w http.ResponseWriter, r *http.Request) {
	if !acceptsJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie application/json.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBytes)
	var request executeRequest
	if err := decodeSingleJSON(r.Body, &request); err != nil {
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
	inputs, validationError := decodeInputs(request.Inputs)
	if validationError != nil {
		writeError(w, validationError.status, validationError.code, validationError.message)
		return
	}
	release := s.budget.TryAcquire()
	if release == nil {
		writeExecutionBusy(w)
		return
	}
	defer release()
	ctx, cancel := context.WithTimeout(r.Context(), execution.RunTimeout)
	defer cancel()
	if request.Trace != nil && !*request.Trace {
		ctx = execution.WithoutTrace(ctx)
	}
	result := s.execution.Execute(ctx, *request.Source, inputs)
	response := executionResponse(result)
	status := http.StatusOK
	if response.Error != nil {
		switch response.Error.Code {
		case string(execution.ErrorInputExhausted), string(execution.ErrorOutputLimit), string(execution.ErrorEventLimit),
			string(execution.ErrorStepLimit), string(execution.ErrorTextLimit):
			status = http.StatusUnprocessableEntity
		case string(execution.ErrorCancelled):
			status = http.StatusRequestTimeout
		case string(execution.ErrorUnavailable):
			status = http.StatusServiceUnavailable
		default:
			status = http.StatusInternalServerError
		}
	}
	writeJSON(w, status, response)
}

func writeExecutionBusy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "1")
	writeError(w, http.StatusServiceUnavailable, "execution_busy", "Todas as vagas de execução estão ocupadas. Tente novamente em instantes.")
}

func acceptsJSON(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == "application/json"
}

func decodeSingleJSON(reader io.Reader, target any) error {
	body, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	if !utf8.Valid(body) {
		return errors.New("UTF-8 inválido")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("mais de um objeto JSON")
		}
		return err
	}
	return nil
}
