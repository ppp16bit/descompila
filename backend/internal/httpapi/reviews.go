package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/ppp16bit/tcc-project/backend/internal/attempts"
)

const MaxReviewRequestBytes = 64 << 10
const maxReviewCommentBytes = 8 << 10

type reviewRequest struct {
	ReviewerName *string           `json:"reviewerName"`
	Comment      *string           `json:"comment"`
	Verdict      *attempts.Verdict `json:"verdict"`
}

type reviewDTO struct {
	AttemptID      string           `json:"attemptId"`
	ReviewerName   string           `json:"reviewerName"`
	ReviewerUserID *string          `json:"reviewerUserId"`
	Comment        string           `json:"comment"`
	Verdict        attempts.Verdict `json:"verdict"`
	CreatedAt      string           `json:"createdAt"`
	UpdatedAt      string           `json:"updatedAt"`
}

func (s *Server) attemptReview(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.getAttemptReview(w, r)
	case http.MethodPut:
		s.putAttemptReview(w, r)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPut)
	}
}

func (s *Server) getAttemptReview(w http.ResponseWriter, r *http.Request) {
	review, err := s.attempts.GetReview(r.Context(), r.PathValue("id"))
	if err != nil {
		writeReviewStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mapReview(review))
}

func (s *Server) putAttemptReview(w http.ResponseWriter, r *http.Request) {
	user, ok := s.identity.optionalUser(w, r)
	if !ok {
		return
	}
	if !acceptsJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie application/json.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxReviewRequestBytes)
	var request reviewRequest
	if err := decodeSingleJSON(r.Body, &request); err != nil {
		writeReviewDecodeError(w, err)
		return
	}
	if user != nil {
		request.ReviewerName = &user.Name
	}
	values, validationError := validateReviewRequest(request)
	if validationError != nil {
		writeError(w, validationError.status, validationError.code, validationError.message)
		return
	}
	if user != nil {
		values.ReviewerUserID = user.ID
	}
	review, created, err := s.attempts.PutReview(r.Context(), r.PathValue("id"), values)
	if err != nil {
		writeReviewStoreError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		w.Header().Set("Location", "/api/attempts/"+url.PathEscape(review.AttemptID)+"/review")
	}
	writeJSON(w, status, mapReview(review))
}

func validateReviewRequest(request reviewRequest) (attempts.ReviewValues, *requestValidationError) {
	if request.ReviewerName == nil {
		return attempts.ReviewValues{}, &requestValidationError{status: http.StatusBadRequest, code: "missing_reviewer_name", message: "O campo 'reviewerName' é obrigatório e deve ser texto."}
	}
	reviewerName := strings.TrimSpace(*request.ReviewerName)
	if reviewerName == "" || utf8.RuneCountInString(reviewerName) > 100 {
		return attempts.ReviewValues{}, &requestValidationError{status: http.StatusBadRequest, code: "invalid_reviewer_name", message: "O nome do avaliador deve ter entre 1 e 100 caracteres Unicode."}
	}
	if request.Comment == nil {
		return attempts.ReviewValues{}, &requestValidationError{status: http.StatusBadRequest, code: "missing_comment", message: "O campo 'comment' é obrigatório e deve ser texto."}
	}
	if strings.TrimSpace(*request.Comment) == "" {
		return attempts.ReviewValues{}, &requestValidationError{status: http.StatusBadRequest, code: "invalid_comment", message: "O comentário não pode conter somente espaços."}
	}
	if len(*request.Comment) > maxReviewCommentBytes {
		return attempts.ReviewValues{}, &requestValidationError{status: http.StatusRequestEntityTooLarge, code: "comment_too_large", message: "O comentário excede o limite de 8192 bytes."}
	}
	if request.Verdict == nil {
		return attempts.ReviewValues{}, &requestValidationError{status: http.StatusBadRequest, code: "missing_verdict", message: "O campo 'verdict' é obrigatório."}
	}
	if *request.Verdict != attempts.VerdictApproved && *request.Verdict != attempts.VerdictNeedsRevision {
		return attempts.ReviewValues{}, &requestValidationError{status: http.StatusBadRequest, code: "invalid_verdict", message: "O parecer deve ser 'approved' ou 'needs_revision'."}
	}
	return attempts.ReviewValues{ReviewerName: reviewerName, Comment: *request.Comment, Verdict: *request.Verdict}, nil
}

func writeReviewDecodeError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", fmt.Sprintf("A requisição excede o limite de %d bytes.", MaxReviewRequestBytes))
		return
	}
	writeDecodeError(w, err)
}

func writeReviewStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, attempts.ErrNotFound):
		writeError(w, http.StatusNotFound, "attempt_not_found", "A tentativa solicitada não foi encontrada.")
	case errors.Is(err, attempts.ErrReviewNotFound):
		writeError(w, http.StatusNotFound, "review_not_found", "A tentativa ainda não possui parecer manual.")
	case errors.Is(err, attempts.ErrAttemptNotFinished):
		writeError(w, http.StatusConflict, "attempt_not_finished", "A tentativa ainda está em avaliação e não pode receber parecer.")
	case errors.Is(err, attempts.ErrReviewAuthorConflict):
		writeError(w, http.StatusForbidden, "review_author_mismatch", "Somente a conta autora pode alterar este parecer identificado.")
	default:
		writeInternalError(w)
	}
}

func mapReview(source attempts.Review) reviewDTO {
	return reviewDTO{AttemptID: source.AttemptID, ReviewerName: source.ReviewerName, Comment: source.Comment,
		ReviewerUserID: optionalUserID(source.ReviewerUserID), Verdict: source.Verdict, CreatedAt: formatResponseTime(source.CreatedAt), UpdatedAt: formatResponseTime(source.UpdatedAt)}
}

func mapOptionalReview(source *attempts.Review) *reviewDTO {
	if source == nil {
		return nil
	}
	mapped := mapReview(*source)
	return &mapped
}
