package programs

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestConcurrentUpdatesReadClockInsideTransaction(t *testing.T) {
	s, _ := openTestStore(t)
	p, err := s.Create(context.Background(), Values{Name: "original", Inputs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	calls := 0
	s.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		if s.db.Stats().InUse != 1 {
			t.Error("clock read without acquired transaction")
		}
		calls++
		return p.CreatedAt.Add(time.Duration(calls) * time.Second)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, err := s.Update(context.Background(), p.ID, Values{Name: "updated", Inputs: []string{""}}); err != nil {
				t.Error(err)
			}
		}()
	}
	close(start)
	wg.Wait()
	got, err := s.Get(context.Background(), p.ID)
	if err != nil || got.ID != p.ID || !got.CreatedAt.Equal(p.CreatedAt) || !got.UpdatedAt.Equal(p.CreatedAt.Add(20*time.Second)) {
		t.Fatalf("%+v %v", got, err)
	}
}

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
