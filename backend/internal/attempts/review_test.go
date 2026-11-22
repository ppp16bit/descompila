package attempts

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
	"github.com/ppp16bit/tcc-project/backend/internal/database"
)

func createAttemptWithState(t *testing.T, store *SQLiteStore, snapshot challenges.Challenge, state State) Attempt {
	t.Helper()
	created, err := store.Create(t.Context(), snapshot.ID, "exiba 0")
	if err != nil {
		t.Fatal(err)
	}
	if state == StateRunning {
		return created
	}
	completed, err := store.Complete(t.Context(), created.ID, Completion{State: state,
		Results: []CaseResult{{Index: 0, Status: CaseWrongOutput, Output: "0\n"}}, PassedCount: 0,
		InterruptionReason: map[State]string{StateInterrupted: "cancelled", StateFailed: "internal_failure"}[state]})
	if err != nil {
		t.Fatal(err)
	}
	return completed
}

func TestSQLiteReviewCreateUpdateAndAttemptSnapshotUnchanged(t *testing.T) {
	db, store, challengeStore, _ := openAttemptStores(t)
	defer db.Close()
	snapshot := createSnapshot(t, challengeStore)
	attempt := createAttemptWithState(t, store, snapshot, StateCompleted)
	before, err := store.Get(t.Context(), attempt.ID)
	if err != nil || before.Review != nil {
		t.Fatalf("before=%+v err=%v", before, err)
	}
	if _, err := store.GetReview(t.Context(), attempt.ID); !errors.Is(err, ErrReviewNotFound) {
		t.Fatalf("missing review err=%v", err)
	}

	createdAt := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return createdAt }
	created, isNew, err := store.PutReview(t.Context(), attempt.ID, ReviewValues{
		ReviewerName: "Ana", Comment: "  Correto.\n世界  ", Verdict: VerdictApproved})
	if err != nil || !isNew || created.CreatedAt != createdAt || created.UpdatedAt != createdAt {
		t.Fatalf("created=%+v new=%v err=%v", created, isNew, err)
	}
	updatedAt := createdAt.Add(time.Minute)
	store.now = func() time.Time { return updatedAt }
	updated, isNew, err := store.PutReview(t.Context(), attempt.ID, ReviewValues{
		ReviewerName: "Bia", Comment: "Revise a explicação.", Verdict: VerdictNeedsRevision})
	if err != nil || isNew || updated.CreatedAt != createdAt || updated.UpdatedAt != updatedAt || updated.Verdict != VerdictNeedsRevision {
		t.Fatalf("updated=%+v new=%v err=%v", updated, isNew, err)
	}

	after, err := store.Get(t.Context(), attempt.ID)
	if err != nil || after.Review == nil || !reflect.DeepEqual(*after.Review, updated) {
		t.Fatalf("after=%+v err=%v", after, err)
	}
	before.Review = nil
	after.Review = nil
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("automatic attempt changed:\nbefore=%+v\nafter=%+v", before, after)
	}
}

func TestSQLiteReviewRejectsRunningAndAcceptsInterruptedAndFailed(t *testing.T) {
	db, store, challengeStore, _ := openAttemptStores(t)
	defer db.Close()
	snapshot := createSnapshot(t, challengeStore)
	values := ReviewValues{ReviewerName: "Ana", Comment: "Parecer.", Verdict: VerdictApproved}
	running := createAttemptWithState(t, store, snapshot, StateRunning)
	if _, _, err := store.PutReview(t.Context(), running.ID, values); !errors.Is(err, ErrAttemptNotFinished) {
		t.Fatalf("running err=%v", err)
	}
	for _, state := range []State{StateInterrupted, StateFailed} {
		attempt := createAttemptWithState(t, store, snapshot, state)
		if review, created, err := store.PutReview(t.Context(), attempt.ID, values); err != nil || !created || review.AttemptID != attempt.ID {
			t.Fatalf("state=%s review=%+v created=%v err=%v", state, review, created, err)
		}
	}
	if _, _, err := store.PutReview(t.Context(), "missing", values); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing put err=%v", err)
	}
	if _, err := store.GetReview(t.Context(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing get err=%v", err)
	}
}

func TestSQLiteReviewPersistsAfterReopen(t *testing.T) {
	db, store, challengeStore, path := openAttemptStores(t)
	snapshot := createSnapshot(t, challengeStore)
	attempt := createAttemptWithState(t, store, snapshot, StateCompleted)
	want, _, err := store.PutReview(t.Context(), attempt.ID, ReviewValues{ReviewerName: "Ágata", Comment: "Linha 1\n  Linha 2  ", Verdict: VerdictApproved})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := NewSQLite(reopened).GetReview(t.Context(), attempt.ID)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got=%+v want=%+v err=%v", got, want, err)
	}
}

func TestSQLiteConcurrentReviewWritesKeepOneCurrentReview(t *testing.T) {
	db, store, challengeStore, _ := openAttemptStores(t)
	defer db.Close()
	attempt := createAttemptWithState(t, store, createSnapshot(t, challengeStore), StateCompleted)
	values := []ReviewValues{
		{ReviewerName: "Ana", Comment: "Primeiro", Verdict: VerdictApproved},
		{ReviewerName: "Bia", Comment: "Segundo", Verdict: VerdictNeedsRevision},
		{ReviewerName: "Caio", Comment: "Terceiro", Verdict: VerdictApproved},
	}
	start := make(chan struct{})
	errorsChannel := make(chan error, len(values))
	var wait sync.WaitGroup
	for _, value := range values {
		value := value
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			_, _, err := store.PutReview(t.Context(), attempt.ID, value)
			errorsChannel <- err
		}()
	}
	close(start)
	wait.Wait()
	close(errorsChannel)
	for err := range errorsChannel {
		if err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := db.SQL().QueryRowContext(t.Context(), "SELECT COUNT(*) FROM attempt_reviews WHERE attempt_id = ?", attempt.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	got, err := store.GetReview(t.Context(), attempt.ID)
	if err != nil {
		t.Fatal(err)
	}
	matched := false
	for _, value := range values {
		if got.ReviewerName == value.ReviewerName && got.Comment == value.Comment && got.Verdict == value.Verdict {
			matched = true
		}
	}
	if !matched {
		t.Fatalf("unexpected final review=%+v", got)
	}
}
