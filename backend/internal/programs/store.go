package programs

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("programa não encontrado")

type Store interface {
	Create(context.Context, Values) (Program, error)
	Get(context.Context, string) (Program, error)
	List(context.Context, int, int) ([]Summary, error)
	Update(context.Context, string, Values) (Program, error)
	Delete(context.Context, string) error
}
