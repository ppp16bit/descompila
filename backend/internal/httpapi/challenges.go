package httpapi

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/ppp16bit/descompila/backend/internal/challenges"
)

type testCaseDTO struct {
	Inputs         []string `json:"inputs"`
	ExpectedOutput string   `json:"expectedOutput"`
}

type challengeDTO struct {
	ID            string                          `json:"id"`
	Title         string                          `json:"title"`
	Difficulty    challenges.Difficulty           `json:"difficulty"`
	Description   string                          `json:"description"`
	InitialSource string                          `json:"initialSource"`
	Status        challenges.Status               `json:"status"`
	TestCases     []testCaseDTO                   `json:"testCases"`
	Visualization int                             `json:"visualization,omitempty"`
	Examples      []challenges.ExampleExplanation `json:"examples,omitempty"`
	CreatedAt     string                          `json:"createdAt"`
	UpdatedAt     string                          `json:"updatedAt"`
}

type challengeSummaryDTO struct {
	ID            string                `json:"id"`
	Title         string                `json:"title"`
	Difficulty    challenges.Difficulty `json:"difficulty"`
	Status        challenges.Status     `json:"status"`
	TestCaseCount int                   `json:"testCaseCount"`
	CreatedAt     string                `json:"createdAt"`
	UpdatedAt     string                `json:"updatedAt"`
}

type challengeListDTO struct {
	Items  []challengeSummaryDTO `json:"items"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
	Total  int                   `json:"total"`
}

func (s *Server) challengesCollection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	limit, offset, status, validationError := challengeListParameters(r.URL.Query())
	if validationError != nil {
		writeError(w, validationError.status, validationError.code, validationError.message)
		return
	}
	page, err := s.challenges.List(r.Context(), status, limit, offset)
	if err != nil {
		writeInternalError(w)
		return
	}
	mapped := make([]challengeSummaryDTO, 0, len(page.Items))
	for _, item := range page.Items {
		mapped = append(mapped, challengeSummaryDTO{ID: item.ID, Title: item.Title, Difficulty: item.Difficulty, Status: item.Status,
			TestCaseCount: item.TestCaseCount, CreatedAt: formatResponseTime(item.CreatedAt), UpdatedAt: formatResponseTime(item.UpdatedAt)})
	}
	writeJSON(w, http.StatusOK, challengeListDTO{Items: mapped, Limit: limit, Offset: offset, Total: page.Total})
}

func (s *Server) challengeByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	challenge, err := s.challenges.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeChallengeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mapChallenge(challenge))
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
	return challengeDTO{ID: challenge.ID, Title: challenge.Title, Difficulty: challenge.Difficulty, Description: challenge.Description,
		InitialSource: challenge.InitialSource, Status: challenge.Status, TestCases: mapTestCases(challenge.PublicCases()),
		Examples: challenge.Examples, Visualization: challenge.Visualization,
		CreatedAt: formatResponseTime(challenge.CreatedAt), UpdatedAt: formatResponseTime(challenge.UpdatedAt)}
}

func mapTestCases(source []challenges.TestCase) []testCaseDTO {
	cases := make([]testCaseDTO, 0, len(source))
	for _, item := range source {
		inputs := make([]string, len(item.Inputs))
		copy(inputs, item.Inputs)
		cases = append(cases, testCaseDTO{Inputs: inputs, ExpectedOutput: item.ExpectedOutput})
	}
	return cases
}

func writeChallengeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, challenges.ErrNotFound) {
		writeError(w, http.StatusNotFound, "challenge_not_found", "O desafio solicitado não foi encontrado.")
		return
	}
	writeInternalError(w)
}
