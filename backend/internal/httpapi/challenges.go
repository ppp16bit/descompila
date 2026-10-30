package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
	"github.com/ppp16bit/tcc-project/backend/internal/execution"
)

const (
	MaxChallengeRequestBytes = 512 << 10
	maxDescriptionBytes      = 16 << 10
	maxTestCases             = 20
	maxExpectedOutputBytes   = 64 << 10
)

type challengeRequest struct {
	Title         *string         `json:"title"`
	Description   *string         `json:"description"`
	InitialSource *string         `json:"initialSource"`
	TestCases     json.RawMessage `json:"testCases"`
}

type testCaseRequest struct {
	Inputs         json.RawMessage `json:"inputs"`
	ExpectedOutput *string         `json:"expectedOutput"`
}

type challengeStatusRequest struct {
	Status *challenges.Status `json:"status"`
}

type testCaseDTO struct {
	Inputs         []string `json:"inputs"`
	ExpectedOutput string   `json:"expectedOutput"`
}

type challengeDTO struct {
	ID            string            `json:"id"`
	Title         string            `json:"title"`
	Description   string            `json:"description"`
	InitialSource string            `json:"initialSource"`
	Status        challenges.Status `json:"status"`
	TestCases     []testCaseDTO     `json:"testCases"`
	CreatedAt     string            `json:"createdAt"`
	UpdatedAt     string            `json:"updatedAt"`
}

type challengeSummaryDTO struct {
	ID            string            `json:"id"`
	Title         string            `json:"title"`
	Status        challenges.Status `json:"status"`
	TestCaseCount int               `json:"testCaseCount"`
	CreatedAt     string            `json:"createdAt"`
	UpdatedAt     string            `json:"updatedAt"`
}

type challengeListDTO struct {
	Items  []challengeSummaryDTO `json:"items"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
}

func (s *Server) challengesCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.createChallenge(w, r)
	case http.MethodGet:
		s.listChallenges(w, r)
	default:
		methodNotAllowed(w, http.MethodPost+", "+http.MethodGet)
	}
}

func (s *Server) challengeByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	switch r.Method {
	case http.MethodGet:
		s.getChallenge(w, r, id)
	case http.MethodPut:
		s.updateChallenge(w, r, id)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPut)
	}
}

func (s *Server) challengeStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		methodNotAllowed(w, http.MethodPatch)
		return
	}
	if !acceptsJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie application/json.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxChallengeRequestBytes)
	var request challengeStatusRequest
	if err := decodeSingleJSON(r.Body, &request); err != nil {
		writeChallengeDecodeError(w, err)
		return
	}
	if request.Status == nil || (*request.Status != challenges.StatusActive && *request.Status != challenges.StatusArchived) {
		writeError(w, http.StatusBadRequest, "invalid_status", "O campo 'status' deve ser 'active' ou 'archived'.")
		return
	}
	challenge, err := s.challenges.SetStatus(r.Context(), r.PathValue("id"), *request.Status)
	if err != nil {
		writeChallengeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mapChallenge(challenge))
}

func (s *Server) createChallenge(w http.ResponseWriter, r *http.Request) {
	values, validationError := readChallengeValues(w, r)
	if validationError != nil {
		writeError(w, validationError.status, validationError.code, validationError.message)
		return
	}
	challenge, err := s.challenges.Create(r.Context(), values)
	if err != nil {
		writeInternalError(w)
		return
	}
	w.Header().Set("Location", "/api/challenges/"+url.PathEscape(challenge.ID))
	writeJSON(w, http.StatusCreated, mapChallenge(challenge))
}

func (s *Server) listChallenges(w http.ResponseWriter, r *http.Request) {
	limit, offset, status, validationError := challengeListParameters(r.URL.Query())
	if validationError != nil {
		writeError(w, validationError.status, validationError.code, validationError.message)
		return
	}
	items, err := s.challenges.List(r.Context(), status, limit, offset)
	if err != nil {
		writeInternalError(w)
		return
	}
	mapped := make([]challengeSummaryDTO, 0, len(items))
	for _, item := range items {
		mapped = append(mapped, challengeSummaryDTO{ID: item.ID, Title: item.Title, Status: item.Status,
			TestCaseCount: item.TestCaseCount, CreatedAt: formatResponseTime(item.CreatedAt), UpdatedAt: formatResponseTime(item.UpdatedAt)})
	}
	writeJSON(w, http.StatusOK, challengeListDTO{Items: mapped, Limit: limit, Offset: offset})
}

func (s *Server) getChallenge(w http.ResponseWriter, r *http.Request, id string) {
	challenge, err := s.challenges.Get(r.Context(), id)
	if err != nil {
		writeChallengeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mapChallenge(challenge))
}

func (s *Server) updateChallenge(w http.ResponseWriter, r *http.Request, id string) {
	values, validationError := readChallengeValues(w, r)
	if validationError != nil {
		writeError(w, validationError.status, validationError.code, validationError.message)
		return
	}
	challenge, err := s.challenges.Update(r.Context(), id, values)
	if err != nil {
		writeChallengeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mapChallenge(challenge))
}

func readChallengeValues(w http.ResponseWriter, r *http.Request) (challenges.Values, *requestValidationError) {
	if !acceptsJSON(r) {
		return challenges.Values{}, &requestValidationError{status: http.StatusUnsupportedMediaType, code: "unsupported_media_type", message: "Envie application/json."}
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxChallengeRequestBytes)
	var request challengeRequest
	if err := decodeSingleJSON(r.Body, &request); err != nil {
		return challenges.Values{}, challengeDecodeError(err)
	}
	if request.Title == nil {
		return challenges.Values{}, invalidChallenge("missing_title", "O campo 'title' é obrigatório e deve ser texto.")
	}
	title := strings.TrimSpace(*request.Title)
	if title == "" || utf8.RuneCountInString(title) > 100 {
		return challenges.Values{}, invalidChallenge("invalid_title", "O título deve ter entre 1 e 100 caracteres Unicode.")
	}
	if request.Description == nil {
		return challenges.Values{}, invalidChallenge("missing_description", "O campo 'description' é obrigatório e deve ser texto.")
	}
	if strings.TrimSpace(*request.Description) == "" {
		return challenges.Values{}, invalidChallenge("invalid_description", "A descrição não pode conter somente espaços.")
	}
	if len(*request.Description) > maxDescriptionBytes {
		return challenges.Values{}, challengeTooLarge("description_too_large", "A descrição excede o limite de 16384 bytes.")
	}
	if request.InitialSource == nil {
		return challenges.Values{}, invalidChallenge("missing_initial_source", "O campo 'initialSource' é obrigatório e deve ser texto; ele pode ser vazio.")
	}
	if len(*request.InitialSource) > execution.MaxSourceBytes {
		return challenges.Values{}, challengeTooLarge("initial_source_too_large", "O código inicial excede o limite de 65536 bytes.")
	}
	testCases, validationError := decodeTestCases(request.TestCases)
	if validationError != nil {
		return challenges.Values{}, validationError
	}
	return challenges.Values{Title: title, Description: *request.Description, InitialSource: *request.InitialSource, TestCases: testCases}, nil
}

func decodeTestCases(raw json.RawMessage) ([]challenges.TestCase, *requestValidationError) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, invalidChallenge("invalid_test_cases", "O campo 'testCases' é obrigatório e deve ser um array com 1 a 20 casos.")
	}
	var requests []testCaseRequest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&requests); err != nil || requests == nil || len(requests) < 1 || len(requests) > maxTestCases {
		return nil, invalidChallenge("invalid_test_cases", "O campo 'testCases' deve ser um array com 1 a 20 casos válidos.")
	}
	result := make([]challenges.TestCase, 0, len(requests))
	for index, request := range requests {
		if len(request.Inputs) == 0 {
			return nil, invalidChallenge("invalid_test_case", fmt.Sprintf("O caso %d deve informar 'inputs' como array de strings.", index+1))
		}
		inputs, inputError := decodeInputs(request.Inputs)
		if inputError != nil {
			return nil, inputError
		}
		if request.ExpectedOutput == nil {
			return nil, invalidChallenge("invalid_test_case", fmt.Sprintf("O caso %d deve informar 'expectedOutput' como texto.", index+1))
		}
		if len(*request.ExpectedOutput) > maxExpectedOutputBytes {
			return nil, challengeTooLarge("expected_output_too_large", fmt.Sprintf("A saída esperada do caso %d excede 65536 bytes.", index+1))
		}
		result = append(result, challenges.TestCase{Inputs: inputs, ExpectedOutput: *request.ExpectedOutput})
	}
	return result, nil
}

func challengeListParameters(query url.Values) (int, int, challenges.Status, *requestValidationError) {
	for key := range query {
		if key != "limit" && key != "offset" && key != "status" {
			return 0, 0, "", invalidQuery("Parâmetro de listagem desconhecido: " + key + ".")
		}
	}
	limit, err := integerParameter(query, "limit", defaultListLimit)
	if err != nil || limit < 1 || limit > maxListLimit {
		return 0, 0, "", invalidQuery("'limit' deve ser um inteiro entre 1 e 100.")
	}
	offset, err := integerParameter(query, "offset", 0)
	if err != nil || offset < 0 {
		return 0, 0, "", invalidQuery("'offset' deve ser um inteiro maior ou igual a zero.")
	}
	statuses, exists := query["status"]
	status := challenges.StatusActive
	if exists {
		if len(statuses) != 1 {
			return 0, 0, "", invalidQuery("'status' deve ser active, archived ou all.")
		}
		switch statuses[0] {
		case string(challenges.StatusActive):
			status = challenges.StatusActive
		case string(challenges.StatusArchived):
			status = challenges.StatusArchived
		case "all":
			status = ""
		default:
			return 0, 0, "", invalidQuery("'status' deve ser active, archived ou all.")
		}
	}
	return limit, offset, status, nil
}

func mapChallenge(challenge challenges.Challenge) challengeDTO {
	cases := make([]testCaseDTO, 0, len(challenge.TestCases))
	for _, item := range challenge.TestCases {
		inputs := make([]string, len(item.Inputs))
		copy(inputs, item.Inputs)
		cases = append(cases, testCaseDTO{Inputs: inputs, ExpectedOutput: item.ExpectedOutput})
	}
	return challengeDTO{ID: challenge.ID, Title: challenge.Title, Description: challenge.Description,
		InitialSource: challenge.InitialSource, Status: challenge.Status, TestCases: cases,
		CreatedAt: formatResponseTime(challenge.CreatedAt), UpdatedAt: formatResponseTime(challenge.UpdatedAt)}
}

func challengeDecodeError(err error) *requestValidationError {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return &requestValidationError{status: http.StatusRequestEntityTooLarge, code: "request_too_large", message: fmt.Sprintf("A requisição excede o limite de %d bytes.", MaxChallengeRequestBytes)}
	}
	return invalidChallenge("invalid_json", "Envie um objeto JSON válido somente com title, description, initialSource e testCases.")
}

func writeChallengeDecodeError(w http.ResponseWriter, err error) {
	validationError := challengeDecodeError(err)
	writeError(w, validationError.status, validationError.code, validationError.message)
}

func invalidChallenge(code, message string) *requestValidationError {
	return &requestValidationError{status: http.StatusBadRequest, code: code, message: message}
}

func challengeTooLarge(code, message string) *requestValidationError {
	return &requestValidationError{status: http.StatusRequestEntityTooLarge, code: code, message: message}
}

func writeChallengeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, challenges.ErrNotFound) {
		writeError(w, http.StatusNotFound, "challenge_not_found", "O desafio solicitado não foi encontrado.")
		return
	}
	writeInternalError(w)
}
