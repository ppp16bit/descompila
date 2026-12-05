package attempts

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("tentativa não encontrada")
var ErrChallengeArchived = errors.New("desafio arquivado")

type Store interface {
	Create(ctx context.Context, challengeID, source string, authors ...Author) (Attempt, error)
	SaveProgress(context.Context, string, []CaseResult, int) error
	Complete(context.Context, string, Completion) (Attempt, error)
	GetForAuthor(ctx context.Context, id, authorID string) (Attempt, error)
	ListForAuthor(ctx context.Context, challengeID, authorID string, limit, offset int) ([]Summary, error)
}
