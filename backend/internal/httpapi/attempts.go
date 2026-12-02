package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/execution"
)

const attemptCleanupTimeout = 5 * time.Second

type attemptRequest struct {
	Source *string `json:"source"`
}

type evaluationDTO struct {
	ChallengeID        string          `json:"challengeId"`
	Source             string          `json:"source"`
	Snapshot           challengeDTO    `json:"snapshot"`
	State              attempts.State  `json:"state"`
	Results            []caseResultDTO `json:"results"`
	PassedCount        int             `json:"passedCount"`
	TotalCount         int             `json:"totalCount"`
	InterruptionReason string          `json:"interruptionReason,omitempty"`
	Error              *apiError       `json:"error,omitempty"`
}

type attemptDTO struct {
	evaluationDTO
	ID          string            `json:"id"`
	Author      *attemptAuthorDTO `json:"author"`
	CreatedAt   string            `json:"createdAt"`
	CompletedAt *string           `json:"completedAt"`
	Review      *reviewDTO        `json:"review"`
}

type caseResultDTO struct {
	Index                int                        `json:"index"`
	Status               attempts.CaseStatus        `json:"status"`
	Output               string                     `json:"output"`
	FirstDifference      *attempts.OutputDifference `json:"firstDifference,omitempty"`
	LogicHints           []attempts.LogicHint       `json:"logicHints,omitempty"`
	LexicalDiagnostics   []attempts.Diagnostic      `json:"lexicalDiagnostics"`
	SyntacticDiagnostics []attempts.Diagnostic      `json:"syntacticDiagnostics"`
	SemanticDiagnostics  []attempts.Diagnostic      `json:"semanticDiagnostics"`
	RuntimeDiagnostics   []attempts.Diagnostic      `json:"runtimeDiagnostics"`
	Started              bool                       `json:"started"`
	Succeeded            bool                       `json:"succeeded"`
	Cancelled            bool                       `json:"cancelled"`
	InputsConsumed       int                        `json:"inputsConsumed"`
	InputsRemaining      int                        `json:"inputsRemaining"`
	Error                *attempts.PublicError      `json:"error,omitempty"`
}

type attemptSummaryDTO struct {
	ID                 string            `json:"id"`
	Author             *attemptAuthorDTO `json:"author"`
	ChallengeID        string            `json:"challengeId"`
	State              attempts.State    `json:"state"`
	PassedCount        int               `json:"passedCount"`
	TotalCount         int               `json:"totalCount"`
	InterruptionReason string            `json:"interruptionReason,omitempty"`
	CreatedAt          string            `json:"createdAt"`
	CompletedAt        *string           `json:"completedAt"`
}

type attemptAuthorDTO struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
}

type attemptListDTO struct {
	Items  []attemptSummaryDTO `json:"items"`
	Limit  int                 `json:"limit"`
	Offset int                 `json:"offset"`
}

type attemptFailureDTO struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	AttemptID string `json:"attemptId,omitempty"`
}

func (s *Server) challengeAttempts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.createAttempt(w, r, r.PathValue("id"))
	case http.MethodGet:
		s.listAttempts(w, r, r.PathValue("id"))
	default:
		methodNotAllowed(w, http.MethodPost+", "+http.MethodGet)
	}
}

func (s *Server) attemptByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	user, ok := s.identity.requiredUser(w, r)
	if !ok {
		return
	}
	attempt, err := s.attempts.GetForAuthor(r.Context(), r.PathValue("id"), user.ID)
	if err != nil {
		writeAttemptStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mapAttempt(attempt, nil))
}

func (s *Server) createAttempt(w http.ResponseWriter, r *http.Request, challengeID string) {
	user, ok := s.identity.resourceCreator(w, r)
	if !ok {
		return
	}
	if !acceptsJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie application/json.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBytes)
	var request attemptRequest
	if err := decodeSingleJSON(r.Body, &request); err != nil {
		writeDecodeError(w, err)
		return
	}
	if !validEvaluationSource(w, request.Source) {
		return
	}
	release := s.budget.TryAcquire()
	if release == nil {
		writeExecutionBusy(w)
		return
	}
	defer release()
	var authors []attempts.Author
	if user != nil {
		authors = append(authors, attempts.Author{UserID: user.ID, Name: user.Name})
	}
	attempt, err := s.attempts.Create(r.Context(), challengeID, *request.Source, authors...)
	if err != nil {
		if errors.Is(err, attempts.ErrChallengeArchived) {
			writeError(w, http.StatusConflict, "challenge_archived", "O desafio está arquivado e não aceita novas tentativas.")
		} else {
			writeChallengeStoreError(w, err)
		}
		return
	}
	completion, evaluationErr := s.evaluator.Evaluate(r.Context(), attempt.Source, attempt.Snapshot.TestCases, func(results []attempts.CaseResult, passed int) error {
		progressContext, cancelProgress := context.WithTimeout(context.Background(), attemptCleanupTimeout)
		defer cancelProgress()
		return s.attempts.SaveProgress(progressContext, attempt.ID, results, passed)
	})
	if evaluationErr != nil {
		cleanupContext, cancelCleanup := context.WithTimeout(context.Background(), attemptCleanupTimeout)
		_, _ = s.attempts.Complete(cleanupContext, attempt.ID, completion)
		cancelCleanup()
		writeJSON(w, http.StatusInternalServerError, attemptFailureDTO{Code: "attempt_persistence_failed",
			Message: "A tentativa foi criada, mas não foi possível persistir seu progresso.", AttemptID: attempt.ID})
		return
	}
	if completion.State == attempts.StateCompleted && r.Context().Err() != nil {
		completion.State = attempts.StateInterrupted
		completion.InterruptionReason = "cancelled"
	}
	cleanupContext, cancelCleanup := context.WithTimeout(context.Background(), attemptCleanupTimeout)
	completed, completeErr := s.attempts.Complete(cleanupContext, attempt.ID, completion)
	cancelCleanup()
	if completeErr != nil {
		writeJSON(w, http.StatusInternalServerError, attemptFailureDTO{Code: "attempt_persistence_failed",
			Message: "A tentativa foi criada, mas não foi possível persistir sua conclusão.", AttemptID: attempt.ID})
		return
	}
	w.Header().Set("Location", "/api/attempts/"+url.PathEscape(completed.ID))
	if completed.State == attempts.StateInterrupted {
		status, issue := evaluationInterruption(completed.InterruptionReason)
		writeJSON(w, status, mapAttempt(completed, issue))
		return
	}
	writeJSON(w, http.StatusCreated, mapAttempt(completed, nil))
}

func (s *Server) listAttempts(w http.ResponseWriter, r *http.Request, challengeID string) {
	user, ok := s.identity.requiredUser(w, r)
	if !ok {
		return
	}
	if _, err := s.challenges.Get(r.Context(), challengeID); err != nil {
		writeChallengeStoreError(w, err)
		return
	}
	limit, offset, validationError := listParameters(r.URL.Query())
	if validationError != nil {
		writeError(w, validationError.status, validationError.code, validationError.message)
		return
	}
	items, err := s.attempts.ListForAuthor(r.Context(), challengeID, user.ID, limit, offset)
	if err != nil {
		writeInternalError(w)
		return
	}
	mapped := make([]attemptSummaryDTO, 0, len(items))
	for _, item := range items {
		mapped = append(mapped, mapAttemptSummary(item))
	}
	writeJSON(w, http.StatusOK, attemptListDTO{Items: mapped, Limit: limit, Offset: offset})
}

func mapAttempt(source attempts.Attempt, responseError *apiError) attemptDTO {
	return attemptDTO{
		evaluationDTO: evaluationDTO{ChallengeID: source.ChallengeID, Source: source.Source,
			Snapshot: mapChallenge(source.Snapshot), State: source.State, Results: mapVisibleCaseResults(source.Results, source.Snapshot.TestCases),
			PassedCount: source.PassedCount, TotalCount: source.TotalCount, InterruptionReason: source.InterruptionReason, Error: responseError},
		ID: source.ID, Author: mapAttemptAuthor(source.Author),
		CreatedAt: formatResponseTime(source.CreatedAt), CompletedAt: formatOptionalResponseTime(source.CompletedAt),
		Review: mapOptionalReview(source.Review),
	}
}

func mapCaseResults(source []attempts.CaseResult) []caseResultDTO {
	return mapVisibleCaseResults(source, nil)
}

func mapVisibleCaseResults(source []attempts.CaseResult, cases []challenges.TestCase) []caseResultDTO {
	results := make([]caseResultDTO, 0, len(source))
	for _, result := range source {
		if result.Index >= 0 && result.Index < len(cases) && cases[result.Index].Hidden {
			continue
		}
		results = append(results, caseResultDTO{Index: result.Index, Status: result.Status, Output: result.Output,
			FirstDifference:    result.FirstDifference,
			LogicHints:         result.LogicHints,
			LexicalDiagnostics: result.LexicalDiagnostics, SyntacticDiagnostics: result.SyntacticDiagnostics,
			SemanticDiagnostics: result.SemanticDiagnostics, RuntimeDiagnostics: result.RuntimeDiagnostics,
			Started: result.Started, Succeeded: result.Succeeded, Cancelled: result.Cancelled,
			InputsConsumed: result.InputsConsumed, InputsRemaining: result.InputsRemaining, Error: result.Error})
	}
	return results
}

func validEvaluationSource(w http.ResponseWriter, source *string) bool {
	if source == nil {
		writeError(w, http.StatusBadRequest, "missing_source", "O campo 'source' é obrigatório e deve ser texto; ele pode ser vazio.")
		return false
	}
	if len(*source) > execution.MaxSourceBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "source_too_large", "O código excede o limite de 65536 bytes.")
		return false
	}
	return true
}

func evaluationInterruption(code string) (int, *apiError) {
	switch code {
	case string(execution.ErrorUnavailable):
		return http.StatusServiceUnavailable, &apiError{Code: code, Message: "O executor está indisponível. Tente novamente em instantes."}
	case "evaluation_timeout":
		return http.StatusRequestTimeout, &apiError{Code: code, Message: "A avaliação excedeu o prazo total de 10 segundos."}
	default:
		return http.StatusRequestTimeout, &apiError{Code: code, Message: "A avaliação foi cancelada."}
	}
}

func mapAttemptSummary(source attempts.Summary) attemptSummaryDTO {
	return attemptSummaryDTO{ID: source.ID, Author: mapAttemptAuthor(source.Author), ChallengeID: source.ChallengeID, State: source.State,
		PassedCount: source.PassedCount, TotalCount: source.TotalCount, InterruptionReason: source.InterruptionReason,
		CreatedAt: formatResponseTime(source.CreatedAt), CompletedAt: formatOptionalResponseTime(source.CompletedAt)}
}

func mapAttemptAuthor(source *attempts.Author) *attemptAuthorDTO {
	if source == nil {
		return nil
	}
	return &attemptAuthorDTO{UserID: source.UserID, Name: source.Name}
}

func formatOptionalResponseTime(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := formatResponseTime(*value)
	return &formatted
}

func writeAttemptStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, attempts.ErrNotFound) {
		writeError(w, http.StatusNotFound, "attempt_not_found", "A tentativa solicitada não foi encontrada.")
		return
	}
	writeInternalError(w)
}
