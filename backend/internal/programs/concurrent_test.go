package programs

import (
	"context"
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
