package attempts

import (
	"context"
	"errors"

	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
)

var ErrNotFound = errors.New("tentativa não encontrada")
var ErrReviewNotFound = errors.New("parecer não encontrado")
var ErrAttemptNotFinished = errors.New("tentativa ainda não finalizada")

type Store interface {
	Create(context.Context, challenges.Challenge, string) (Attempt, error)
	SaveProgress(context.Context, string, []CaseResult, int) error
	Complete(context.Context, string, Completion) (Attempt, error)
	Get(context.Context, string) (Attempt, error)
	List(context.Context, string, int, int) ([]Summary, error)
	InterruptRunning(context.Context, string) (int, error)
	PutReview(context.Context, string, ReviewValues) (Review, bool, error)
	GetReview(context.Context, string) (Review, error)
}
