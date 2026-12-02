package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
)

type evaluateFreeRequest struct {
	Source *string         `json:"source"`
	Cases  json.RawMessage `json:"cases"`
}

type freeEvaluationDTO struct {
	Source             string          `json:"source"`
	Cases              []testCaseDTO   `json:"cases"`
	State              attempts.State  `json:"state"`
	Results            []caseResultDTO `json:"results"`
	PassedCount        int             `json:"passedCount"`
	TotalCount         int             `json:"totalCount"`
	InterruptionReason string          `json:"interruptionReason,omitempty"`
	Error              *apiError       `json:"error,omitempty"`
}

func (s *Server) evaluateFree(w http.ResponseWriter, r *http.Request) {
	if !acceptsJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie application/json.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxChallengeRequestBytes)
	var request evaluateFreeRequest
	if err := decodeSingleJSON(r.Body, &request); err != nil {
		writeDecodeError(w, err)
		return
	}
	if !validEvaluationSource(w, request.Source) {
		return
	}
	cases, validation := decodeEvaluationCases(request.Cases, "cases")
	if validation != nil {
		writeError(w, validation.status, validation.code, validation.message)
		return
	}
	if len(cases) == 0 {
		writeError(w, http.StatusBadRequest, "missing_test_cases", "Adicione ao menos um caso de teste.")
		return
	}
	release := s.budget.TryAcquire()
	if release == nil {
		writeExecutionBusy(w)
		return
	}
	defer release()

	completion, err := s.evaluator.Evaluate(r.Context(), *request.Source, cases, nil)
	if err != nil {
		writeInternalError(w)
		return
	}
	response := freeEvaluationDTO{
		Source: *request.Source, Cases: mapTestCases(cases), State: completion.State,
		Results: mapCaseResults(completion.Results), PassedCount: completion.PassedCount,
		TotalCount: len(cases), InterruptionReason: completion.InterruptionReason,
	}
	status := http.StatusOK
	if completion.State == attempts.StateInterrupted {
		status, response.Error = evaluationInterruption(completion.InterruptionReason)
	}
	writeJSON(w, status, response)
}
