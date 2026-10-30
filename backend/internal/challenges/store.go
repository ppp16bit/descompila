package challenges

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("desafio não encontrado")

type Store interface {
	Create(context.Context, Values) (Challenge, error)
	Get(context.Context, string) (Challenge, error)
	List(context.Context, Status, int, int) ([]Summary, error)
	Update(context.Context, string, Values) (Challenge, error)
	SetStatus(context.Context, string, Status) (Challenge, error)
}
