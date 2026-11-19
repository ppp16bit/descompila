package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/attempts"
	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
	"github.com/ppp16bit/tcc-project/backend/internal/execution"
)

const attemptCleanupTimeout = 5 * time.Second

type attemptRequest struct {
	Source *string `json:"source"`
}

type attemptDTO struct {
	ID                 string            `json:"id"`
	Author             *attemptAuthorDTO `json:"author"`
	ChallengeID        string            `json:"challengeId"`
	Source             string            `json:"source"`
	Snapshot           challengeDTO      `json:"snapshot"`
	State              attempts.State    `json:"state"`
	Results            []caseResultDTO   `json:"results"`
	PassedCount        int               `json:"passedCount"`
	TotalCount         int               `json:"totalCount"`
	InterruptionReason string            `json:"interruptionReason,omitempty"`
	CreatedAt          string            `json:"createdAt"`
	CompletedAt        *string           `json:"completedAt"`
	Review             *reviewDTO        `json:"review"`
	Error              *apiError         `json:"error,omitempty"`
}

type caseResultDTO struct {
	Index                int                   `json:"index"`
	Status               attempts.CaseStatus   `json:"status"`
	Output               string                `json:"output"`
	LexicalDiagnostics   []attempts.Diagnostic `json:"lexicalDiagnostics"`
	SyntacticDiagnostics []attempts.Diagnostic `json:"syntacticDiagnostics"`
	SemanticDiagnostics  []attempts.Diagnostic `json:"semanticDiagnostics"`
	RuntimeDiagnostics   []attempts.Diagnostic `json:"runtimeDiagnostics"`
	Started              bool                  `json:"started"`
	Succeeded            bool                  `json:"succeeded"`
	Cancelled            bool                  `json:"cancelled"`
	InputsConsumed       int                   `json:"inputsConsumed"`
	InputsRemaining      int                   `json:"inputsRemaining"`
	Error                *attempts.PublicError `json:"error,omitempty"`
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
	attempt, err := s.attempts.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeAttemptStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mapAttempt(attempt, nil))
}

func (s *Server) createAttempt(w http.ResponseWriter, r *http.Request, challengeID string) {
	user, ok := s.identity.optionalUser(w, r)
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
	if request.Source == nil {
		writeError(w, http.StatusBadRequest, "missing_source", "O campo 'source' é obrigatório e deve ser texto; ele pode ser vazio.")
		return
	}
	if len(*request.Source) > execution.MaxSourceBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "source_too_large", "O código excede o limite de 65536 bytes.")
		return
	}
	snapshot, err := s.challenges.Get(r.Context(), challengeID)
	if err != nil {
		writeChallengeStoreError(w, err)
		return
	}
	if snapshot.Status == challenges.StatusArchived {
		writeError(w, http.StatusConflict, "challenge_archived", "O desafio está arquivado e não aceita novas tentativas.")
		return
	}
	var authors []attempts.Author
	if user != nil {
		authors = append(authors, attempts.Author{UserID: user.ID, Name: user.Name})
	}
	attempt, err := s.attempts.Create(r.Context(), snapshot, *request.Source, authors...)
	if err != nil {
		writeInternalError(w)
		return
	}
	completion, evaluationErr := s.evaluator.Evaluate(r.Context(), attempt, func(results []attempts.CaseResult, passed int) error {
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
		code := completed.InterruptionReason
		message := "A avaliação foi cancelada."
		if code == "evaluation_timeout" {
			message = "A avaliação excedeu o prazo cooperativo total de 10 segundos."
		}
		writeJSON(w, http.StatusRequestTimeout, mapAttempt(completed, &apiError{Code: code, Message: message}))
		return
	}
	writeJSON(w, http.StatusCreated, mapAttempt(completed, nil))
}

func (s *Server) listAttempts(w http.ResponseWriter, r *http.Request, challengeID string) {
	if _, err := s.challenges.Get(r.Context(), challengeID); err != nil {
		writeChallengeStoreError(w, err)
		return
	}
	limit, offset, validationError := listParameters(r.URL.Query())
	if validationError != nil {
		writeError(w, validationError.status, validationError.code, validationError.message)
		return
	}
	items, err := s.attempts.List(r.Context(), challengeID, limit, offset)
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
	results := make([]caseResultDTO, 0, len(source.Results))
	for _, result := range source.Results {
		results = append(results, caseResultDTO{Index: result.Index, Status: result.Status, Output: result.Output,
			LexicalDiagnostics: result.LexicalDiagnostics, SyntacticDiagnostics: result.SyntacticDiagnostics,
			SemanticDiagnostics: result.SemanticDiagnostics, RuntimeDiagnostics: result.RuntimeDiagnostics,
			Started: result.Started, Succeeded: result.Succeeded, Cancelled: result.Cancelled,
			InputsConsumed: result.InputsConsumed, InputsRemaining: result.InputsRemaining, Error: result.Error})
	}
	return attemptDTO{ID: source.ID, Author: mapAttemptAuthor(source.Author), ChallengeID: source.ChallengeID, Source: source.Source,
		Snapshot: mapChallenge(source.Snapshot), State: source.State, Results: results,
		PassedCount: source.PassedCount, TotalCount: source.TotalCount, InterruptionReason: source.InterruptionReason,
		CreatedAt: formatResponseTime(source.CreatedAt), CompletedAt: formatOptionalResponseTime(source.CompletedAt),
		Review: mapOptionalReview(source.Review), Error: responseError}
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
