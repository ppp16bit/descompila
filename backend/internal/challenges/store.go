package challenges

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("desafio não encontrado")

type Store interface {
	Get(context.Context, string) (Challenge, error)
	List(context.Context, Status, int, int) (Page, error)
}
