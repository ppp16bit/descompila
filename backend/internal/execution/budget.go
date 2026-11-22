package execution

import "errors"

const MaxConcurrentRuns = 8

var ErrBusy = errors.New("limite de execuções simultâneas atingido")

// Budget bounds the number of evaluations admitted by a single API process.
// An evaluation holds its slot until it stops using the interpreter.
type Budget struct {
	slots chan struct{}
}

func NewBudget(limit int) *Budget {
	return &Budget{slots: make(chan struct{}, limit)}
}

// TryAcquire returns a release function, or nil when the budget is full.
func (b *Budget) TryAcquire() func() {
	if b == nil {
		return func() {}
	}
	select {
	case b.slots <- struct{}{}:
		return func() { <-b.slots }
	default:
		return nil
	}
}
