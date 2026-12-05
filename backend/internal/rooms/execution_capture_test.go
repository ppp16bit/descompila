package rooms

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/reearth/ygo/crdt"
	ysync "github.com/reearth/ygo/sync"
)

func TestExecutionCaptureSerializesConcurrentInputAndSourceChanges(t *testing.T) {
	m, _ := testManager(t)
	r, p := membership(t, m)
	source := "var valor: numero\nleia valor\nescreva valor"
	setRoomSource(t, m, r.RoomID, source)
	if _, err := m.UpdateInputs(r.RoomID, p.ResumeToken, 0, []string{"5"}); err != nil {
		t.Fatal(err)
	}
	d := m.rooms[r.RoomID].doc
	peer, err := d.Add("writer", "Writer", "#555555", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Remove(peer)
	replica := crdt.New()
	defer replica.Destroy()
	d.mu.Lock()
	state := crdt.EncodeStateAsUpdateV1(d.doc, nil)
	d.mu.Unlock()
	if err := crdt.ApplyUpdateV1(replica, state, nil); err != nil {
		t.Fatal(err)
	}
	text := replica.GetText("source")
	length := text.Len()
	replica.Transact(func(tx *crdt.Transaction) { text.Delete(tx, 0, length); text.Insert(tx, 0, "escreva 99", nil) })
	changed := frame(0, ysync.EncodeUpdate(replica.EncodeStateAsUpdate()), false)
	type admission struct {
		status ExecutionStatus
		err    error
	}
	admitted := make(chan admission, 1)
	workerRelease := make(chan struct{})
	d.mu.Lock()
	go func() {
		s, e := m.StartExecution(r.RoomID, p.ResumeToken, source, 1, func(ctx context.Context, s string, in []string) execution.Result {
			<-workerRelease
			return service().Execute(ctx, s, in)
		})
		admitted <- admission{s, e}
	}()
	// This manager has no maintenance goroutine: only StartExecution can own
	// m.mu now, while waiting for the document lock inside snapshot capture.
	deadline := time.Now().Add(3 * time.Second)
	for m.mu.TryLock() {
		m.mu.Unlock()
		if time.Now().After(deadline) {
			d.mu.Unlock()
			t.Fatal("capture did not acquire manager lock")
		}
		runtime.Gosched()
	}
	updated, edited := make(chan error, 1), make(chan error, 1)
	go func() { _, e := m.UpdateInputs(r.RoomID, p.ResumeToken, 1, []string{"8"}); updated <- e }()
	go func() { edited <- d.Receive(peer, changed) }()
	d.mu.Unlock()
	a := <-admitted
	if a.err == nil {
		value, err := m.GetExecution(r.RoomID, p.ResumeToken, a.status.ID)
		if err != nil || value.Snapshot.Source != source || len(value.Snapshot.Inputs) != 1 || value.Snapshot.Inputs[0] != "5" || value.Snapshot.InputsRevision != 1 {
			t.Fatalf("mixed snapshot: %+v %v", value, err)
		}
	} else if !errors.Is(a.err, ErrSourceConflict) {
		t.Fatal(a.err)
	}
	if err := <-updated; err != nil {
		t.Fatal(err)
	}
	if err := <-edited; err != nil {
		t.Fatal(err)
	}
	close(workerRelease)
	if a.err == nil {
		waitExecution(t, m, r.RoomID)
		value, _ := m.GetExecution(r.RoomID, p.ResumeToken, a.status.ID)
		if value.Result.Output != "5\n" {
			t.Fatalf("execution used live state: %q", value.Result.Output)
		}
	}
}

func TestCompletedQuotaResultSurvivesLateCancellation(t *testing.T) {
	m, _ := testManager(t)
	r, p := membership(t, m)
	source := "enquanto verdadeiro:\n    var valor = 1"
	setRoomSource(t, m, r.RoomID, source)
	computed, release := make(chan struct{}), make(chan struct{})
	status, err := m.StartExecution(r.RoomID, p.ResumeToken, source, 0, func(ctx context.Context, s string, in []string) execution.Result {
		result := service().Execute(ctx, s, in)
		close(computed)
		<-release
		return result
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, computed)
	if _, err := m.CancelExecution(r.RoomID, p.ResumeToken, status.ID); err != nil {
		t.Fatal(err)
	}
	close(release)
	waitExecution(t, m, r.RoomID)
	value, _ := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
	if execution.ClassifyError(value.Result.Language) != execution.ErrorStepLimit || !value.Result.TraceTruncated || len(value.Result.Events) != execution.MaxEvents || value.Status.CancellationReason != "" {
		t.Fatalf("quota was reclassified: %+v", value)
	}
}
