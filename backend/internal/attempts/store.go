package attempts

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("tentativa não encontrada")
var ErrChallengeArchived = errors.New("desafio arquivado")
var ErrReviewNotFound = errors.New("parecer não encontrado")
var ErrAttemptNotFinished = errors.New("tentativa ainda não finalizada")
var ErrReviewAuthorConflict = errors.New("parecer pertence a outra conta")

type Store interface {
	Create(ctx context.Context, challengeID, source string, authors ...Author) (Attempt, error)
	SaveProgress(context.Context, string, []CaseResult, int) error
	Complete(context.Context, string, Completion) (Attempt, error)
	GetForAuthor(ctx context.Context, id, authorID string) (Attempt, error)
	ListForAuthor(ctx context.Context, challengeID, authorID string, limit, offset int) ([]Summary, error)
	InterruptRunning(context.Context, string) (int, error)
	PutReviewForAuthor(ctx context.Context, attemptID string, values ReviewValues) (Review, bool, error)
	GetReviewForAuthor(ctx context.Context, attemptID, authorID string) (Review, error)
}
