package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ppp16bit/tcc-project/backend/internal/execution"
	"github.com/ppp16bit/tcc-project/backend/internal/programs"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

type programRequest struct {
	Name   *string         `json:"name"`
	Source *string         `json:"source"`
	Inputs json.RawMessage `json:"inputs"`
}

type programDTO struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Source    string   `json:"source"`
	Inputs    []string `json:"inputs"`
	CreatedAt string   `json:"createdAt"`
	UpdatedAt string   `json:"updatedAt"`
}

type programSummaryDTO struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type programListDTO struct {
	Items  []programSummaryDTO `json:"items"`
	Limit  int                 `json:"limit"`
	Offset int                 `json:"offset"`
}

func (s *Server) programsCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.createProgram(w, r)
	case http.MethodGet:
		s.listPrograms(w, r)
	default:
		methodNotAllowed(w, http.MethodPost+", "+http.MethodGet)
	}
}

func (s *Server) programByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	switch r.Method {
	case http.MethodGet:
		s.getProgram(w, r, id)
	case http.MethodPut:
		s.updateProgram(w, r, id)
	case http.MethodDelete:
		s.deleteProgram(w, r, id)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPut+", "+http.MethodDelete)
	}
}

func (s *Server) createProgram(w http.ResponseWriter, r *http.Request) {
	values, validationError := readProgramValues(w, r)
	if validationError != nil {
		writeError(w, validationError.status, validationError.code, validationError.message)
		return
	}
	program, err := s.programs.Create(r.Context(), values)
	if err != nil {
		writeInternalError(w)
		return
	}
	w.Header().Set("Location", "/api/programs/"+url.PathEscape(program.ID))
	writeJSON(w, http.StatusCreated, mapProgram(program))
}

func (s *Server) listPrograms(w http.ResponseWriter, r *http.Request) {
	limit, offset, validationError := listParameters(r.URL.Query())
	if validationError != nil {
		writeError(w, validationError.status, validationError.code, validationError.message)
		return
	}
	items, err := s.programs.List(r.Context(), limit, offset)
	if err != nil {
		writeInternalError(w)
		return
	}
	mapped := make([]programSummaryDTO, 0, len(items))
	for _, item := range items {
		mapped = append(mapped, programSummaryDTO{ID: item.ID, Name: item.Name, CreatedAt: formatResponseTime(item.CreatedAt), UpdatedAt: formatResponseTime(item.UpdatedAt)})
	}
	writeJSON(w, http.StatusOK, programListDTO{Items: mapped, Limit: limit, Offset: offset})
}

func (s *Server) getProgram(w http.ResponseWriter, r *http.Request, id string) {
	program, err := s.programs.Get(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mapProgram(program))
}

func (s *Server) updateProgram(w http.ResponseWriter, r *http.Request, id string) {
	values, validationError := readProgramValues(w, r)
	if validationError != nil {
		writeError(w, validationError.status, validationError.code, validationError.message)
		return
	}
	program, err := s.programs.Update(r.Context(), id, values)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mapProgram(program))
}

func (s *Server) deleteProgram(w http.ResponseWriter, r *http.Request, id string) {
	if err := s.programs.Delete(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func readProgramValues(w http.ResponseWriter, r *http.Request) (programs.Values, *requestValidationError) {
	if !acceptsJSON(r) {
		return programs.Values{}, &requestValidationError{status: http.StatusUnsupportedMediaType, code: "unsupported_media_type", message: "Envie application/json."}
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBytes)
	var request programRequest
	if err := decodeSingleJSON(r.Body, &request); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return programs.Values{}, &requestValidationError{status: http.StatusRequestEntityTooLarge, code: "request_too_large", message: fmt.Sprintf("A requisição excede o limite de %d bytes.", MaxRequestBytes)}
		}
		return programs.Values{}, &requestValidationError{status: http.StatusBadRequest, code: "invalid_json", message: "Envie um objeto JSON válido somente com name, source e inputs."}
	}
	if request.Name == nil {
		return programs.Values{}, &requestValidationError{status: http.StatusBadRequest, code: "missing_name", message: "O campo 'name' é obrigatório e deve ser texto."}
	}
	name := strings.TrimSpace(*request.Name)
	if name == "" {
		return programs.Values{}, &requestValidationError{status: http.StatusBadRequest, code: "invalid_name", message: "O nome do programa não pode ficar vazio."}
	}
	if utf8.RuneCountInString(name) > 100 {
		return programs.Values{}, &requestValidationError{status: http.StatusBadRequest, code: "invalid_name", message: "O nome do programa deve ter no máximo 100 caracteres Unicode."}
	}
	if request.Source == nil {
		return programs.Values{}, &requestValidationError{status: http.StatusBadRequest, code: "missing_source", message: "O campo 'source' é obrigatório e deve ser texto; ele pode ser vazio."}
	}
	if len(*request.Source) > execution.MaxSourceBytes {
		return programs.Values{}, &requestValidationError{status: http.StatusRequestEntityTooLarge, code: "source_too_large", message: "O código excede o limite de 65536 bytes."}
	}
	inputs, inputError := decodeInputs(request.Inputs)
	if inputError != nil {
		return programs.Values{}, inputError
	}
	return programs.Values{Name: name, Source: *request.Source, Inputs: inputs}, nil
}

func listParameters(query url.Values) (int, int, *requestValidationError) {
	for key := range query {
		if key != "limit" && key != "offset" {
			return 0, 0, invalidQuery("Parâmetro de paginação desconhecido: " + key + ".")
		}
	}
	limit, err := integerParameter(query, "limit", defaultListLimit)
	if err != nil || limit < 1 || limit > maxListLimit {
		return 0, 0, invalidQuery("'limit' deve ser um inteiro entre 1 e 100.")
	}
	offset, err := integerParameter(query, "offset", 0)
	if err != nil || offset < 0 {
		return 0, 0, invalidQuery("'offset' deve ser um inteiro maior ou igual a zero.")
	}
	return limit, offset, nil
}

func integerParameter(query url.Values, name string, fallback int) (int, error) {
	values, exists := query[name]
	if !exists {
		return fallback, nil
	}
	if len(values) != 1 || values[0] == "" {
		return 0, errors.New("parâmetro inválido")
	}
	return strconv.Atoi(values[0])
}

func invalidQuery(message string) *requestValidationError {
	return &requestValidationError{status: http.StatusBadRequest, code: "invalid_pagination", message: message}
}

func mapProgram(program programs.Program) programDTO {
	inputs := make([]string, len(program.Inputs))
	copy(inputs, program.Inputs)
	return programDTO{ID: program.ID, Name: program.Name, Source: program.Source, Inputs: inputs, CreatedAt: formatResponseTime(program.CreatedAt), UpdatedAt: formatResponseTime(program.UpdatedAt)}
}

func formatResponseTime(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, programs.ErrNotFound) {
		writeError(w, http.StatusNotFound, "program_not_found", "O programa solicitado não foi encontrado.")
		return
	}
	writeInternalError(w)
}

func writeInternalError(w http.ResponseWriter) {
	writeError(w, http.StatusInternalServerError, "internal_error", "Não foi possível concluir a operação.")
}

func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "O método HTTP não é permitido nesta rota.")
}
