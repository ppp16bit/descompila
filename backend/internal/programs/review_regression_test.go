package programs

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestConcurrentUpdateDelete(t *testing.T) {
	s, _ := openTestStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for i := 0; i < 30; i++ {
		p, err := s.Create(t.Context(), Values{Name: "draft"})
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		updated := make(chan error, 1)
		deleted := make(chan error, 1)
		go func() { <-start; _, e := s.Update(ctx, p.ID, Values{Name: "updated"}); updated <- e }()
		go func() { <-start; deleted <- s.Delete(ctx, p.ID) }()
		close(start)
		if e := <-updated; e != nil && !errors.Is(e, ErrNotFound) {
			t.Fatal(e)
		}
		if e := <-deleted; e != nil {
			t.Fatal(e)
		}
		if _, e := s.Get(t.Context(), p.ID); !errors.Is(e, ErrNotFound) {
			t.Fatal(e)
		}
		if _, e := s.Update(t.Context(), p.ID, Values{Name: "later"}); !errors.Is(e, ErrNotFound) {
			t.Fatal(e)
		}
	}
}

func TestOpenSQLiteFailsForDirectory(t *testing.T) {
	s, err := OpenSQLite(t.Context(), t.TempDir())
	if err == nil || s != nil {
		if s != nil {
			s.Close()
		}
		t.Fatalf("store=%v err=%v", s, err)
	}
}
