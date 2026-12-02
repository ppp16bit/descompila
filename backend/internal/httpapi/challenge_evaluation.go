package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
)

const (
	MaxChallengeRequestBytes = 512 << 10
	maxTestCases             = 20
	maxExpectedOutputBytes   = 64 << 10
)

type testCaseRequest struct {
	Inputs         json.RawMessage `json:"inputs"`
	ExpectedOutput *string         `json:"expectedOutput"`
}

type evaluateChallengeRequest struct {
	Source      *string         `json:"source"`
	CustomCases json.RawMessage `json:"customCases"`
}

type evaluationPreviewDTO struct {
	evaluationDTO
	CustomCases []testCaseDTO `json:"customCases"`
}

func (s *Server) evaluateChallenge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !acceptsJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie application/json.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxChallengeRequestBytes)
	var request evaluateChallengeRequest
	if err := decodeSingleJSON(r.Body, &request); err != nil {
		writeDecodeError(w, err)
		return
	}
	if !validEvaluationSource(w, request.Source) {
		return
	}
	custom, validation := decodeEvaluationCases(request.CustomCases, "customCases")
	if validation != nil {
		writeError(w, validation.status, validation.code, validation.message)
		return
	}
	snapshot, err := s.challenges.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeChallengeStoreError(w, err)
		return
	}
	release := s.budget.TryAcquire()
	if release == nil {
		writeExecutionBusy(w)
		return
	}
	defer release()

	cases := slices.Concat(snapshot.PublicCases(), custom)
	completion, err := s.evaluator.Evaluate(r.Context(), *request.Source, cases, nil)
	if err != nil {
		writeInternalError(w)
		return
	}
	response := evaluationPreviewDTO{
		evaluationDTO: evaluationDTO{ChallengeID: snapshot.ID, Source: *request.Source, Snapshot: mapChallenge(snapshot),
			State: completion.State, Results: mapCaseResults(completion.Results), PassedCount: completion.PassedCount,
			TotalCount: len(cases), InterruptionReason: completion.InterruptionReason},
		CustomCases: mapTestCases(custom),
	}
	status := http.StatusOK
	if completion.State == attempts.StateInterrupted {
		status, response.Error = evaluationInterruption(completion.InterruptionReason)
	}
	writeJSON(w, status, response)
}

func decodeEvaluationCases(raw json.RawMessage, field string) ([]challenges.TestCase, *requestValidationError) {
	if len(raw) == 0 {
		return nil, nil
	}
	var requests []testCaseRequest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&requests); err != nil || requests == nil || len(requests) > maxTestCases {
		return nil, invalidChallenge("invalid_test_cases", fmt.Sprintf("O campo '%s' deve ser um array com até %d casos válidos.", field, maxTestCases))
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

func invalidChallenge(code, message string) *requestValidationError {
	return &requestValidationError{status: http.StatusBadRequest, code: code, message: message}
}

func challengeTooLarge(code, message string) *requestValidationError {
	return &requestValidationError{status: http.StatusRequestEntityTooLarge, code: code, message: message}
}
