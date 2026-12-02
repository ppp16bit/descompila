package attempts

import (
	"errors"
	"reflect"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/database"
)

func seedAuthors(t *testing.T, db *database.SQLite) {
	t.Helper()
	for _, id := range []string{"ana", "bia"} {
		if _, err := db.SQL().Exec(`INSERT INTO users (id,name,name_key,password_hash,profile_role,created_at)
			VALUES (?,?,?,'test-only-credential','aluno','2026-01-01T00:00:00Z')`, id, id, id); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAttemptAuthorSnapshotSurvivesProgressRecoveryAndReopen(t *testing.T) {
	db, store, challenges, path := openAttemptStores(t)
	seedAuthors(t, db)
	snapshot := createSnapshot(t, challenges)
	author := Author{UserID: "ana", Name: "Ana"}
	first, err := store.Create(t.Context(), snapshot.ID, "escreva 10", author)
	if err != nil || first.Author == nil || *first.Author != author {
		t.Fatal(first, err)
	}
	second, err := store.Create(t.Context(), snapshot.ID, "escreva 20", Author{UserID: "bia", Name: "Bia"})
	if err != nil {
		t.Fatal(err)
	}
	guest, err := store.Create(t.Context(), snapshot.ID, "escreva 0")
	if err != nil || guest.Author != nil {
		t.Fatal(guest, err)
	}
	progress := []CaseResult{{Index: 0, Status: CasePassed, Output: "10\n"}}
	if err := store.SaveProgress(t.Context(), first.ID, progress, 1); err != nil {
		t.Fatal(err)
	}
	completed, err := store.Complete(t.Context(), first.ID, Completion{State: StateCompleted, Results: progress, PassedCount: 1})
	if err != nil || completed.Author == nil || *completed.Author != author {
		t.Fatal(completed, err)
	}
	first.Author.Name = "caller mutation"
	if count, err := store.InterruptRunning(t.Context(), "server_restarted"); err != nil || count != 2 {
		t.Fatal(count, err)
	}
	if _, err := db.SQL().Exec(`UPDATE users SET name='Nome atualizado' WHERE id='ana'`); err != nil {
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
	store = NewSQLite(reopened)
	got, err := store.Get(t.Context(), first.ID)
	if err != nil || got.Author == nil || *got.Author != author || !reflect.DeepEqual(got.Snapshot, snapshot) || !reflect.DeepEqual(got.Results, progress) {
		t.Fatal(got, err)
	}
	got.Author.Name = "another mutation"
	items, err := store.List(t.Context(), snapshot.ID, 20, 0)
	if err != nil || len(items) != 3 {
		t.Fatal(items, err)
	}
	for _, item := range items {
		switch item.ID {
		case first.ID:
			if item.Author == nil || *item.Author != author {
				t.Fatal(item)
			}
		case second.ID:
			if item.Author == nil || item.Author.UserID != "bia" || item.State != StateInterrupted {
				t.Fatal(item)
			}
		case guest.ID:
			if item.Author != nil {
				t.Fatal("guest acquired an account")
			}
		}
	}
}

func TestReviewAuthorshipCannotBeOverwrittenByAnotherActor(t *testing.T) {
	db, store, challenges, _ := openAttemptStores(t)
	defer db.Close()
	seedAuthors(t, db)
	snapshot := createSnapshot(t, challenges)
	attempt, err := store.Create(t.Context(), snapshot.ID, "escreva 0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Complete(t.Context(), attempt.ID, Completion{State: StateCompleted, Results: []CaseResult{}}); err != nil {
		t.Fatal(err)
	}
	old, created, err := store.PutReview(t.Context(), attempt.ID, ReviewValues{ReviewerName: "Ana", Comment: "Guest version", Verdict: VerdictApproved})
	if err != nil || !created || old.ReviewerUserID != "" {
		t.Fatal(old, created, err)
	}
	identified, created, err := store.PutReview(t.Context(), attempt.ID, ReviewValues{ReviewerName: "Ana", ReviewerUserID: "ana", Comment: "New signed version", Verdict: VerdictNeedsRevision})
	if err != nil || created || identified.ReviewerUserID != "ana" || !identified.CreatedAt.Equal(old.CreatedAt) {
		t.Fatal(identified, created, err)
	}
	for _, other := range []string{"", "bia"} {
		_, _, err := store.PutReview(t.Context(), attempt.ID, ReviewValues{ReviewerName: "Spoof", ReviewerUserID: other, Comment: "Overwrite", Verdict: VerdictApproved})
		if !errors.Is(err, ErrReviewAuthorConflict) {
			t.Fatal(other, err)
		}
	}
	got, err := store.Get(t.Context(), attempt.ID)
	if err != nil || got.Review == nil || !reflect.DeepEqual(*got.Review, identified) || got.Author != nil || got.PassedCount != 0 {
		t.Fatal(got, err)
	}
	updated, created, err := store.PutReview(t.Context(), attempt.ID, ReviewValues{ReviewerName: "Ana", ReviewerUserID: "ana", Comment: "Author update", Verdict: VerdictApproved})
	if err != nil || created || updated.ReviewerUserID != "ana" {
		t.Fatal(updated, err)
	}
}

func TestConcurrentReviewClaimHasOneCanonicalAuthor(t *testing.T) {
	db, store, challenges, _ := openAttemptStores(t)
	defer db.Close()
	seedAuthors(t, db)
	snapshot := createSnapshot(t, challenges)
	attempt, err := store.Create(t.Context(), snapshot.ID, "escreva 0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Complete(t.Context(), attempt.ID, Completion{State: StateCompleted, Results: []CaseResult{}}); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	finished := make(chan error, 2)
	for _, id := range []string{"ana", "bia"} {
		go func() {
			<-start
			_, _, err := store.PutReview(t.Context(), attempt.ID, ReviewValues{ReviewerName: id, ReviewerUserID: id, Comment: id, Verdict: VerdictApproved})
			finished <- err
		}()
	}
	close(start)
	first, second := <-finished, <-finished
	if !(first == nil && errors.Is(second, ErrReviewAuthorConflict) || second == nil && errors.Is(first, ErrReviewAuthorConflict)) {
		t.Fatal(first, second)
	}
	review, err := store.GetReview(t.Context(), attempt.ID)
	if err != nil || review.ReviewerUserID == "" || review.ReviewerUserID != review.Comment {
		t.Fatal(review, err)
	}
}

func TestAttemptRejectsIncompleteOrMissingAccountAuthor(t *testing.T) {
	db, store, challenges, _ := openAttemptStores(t)
	defer db.Close()
	snapshot := createSnapshot(t, challenges)
	for _, authors := range [][]Author{{{UserID: "missing", Name: "Name"}}, {{UserID: "missing"}}, {{Name: "Name"}}, {{UserID: "a", Name: "A"}, {UserID: "b", Name: "B"}}} {
		if _, err := store.Create(t.Context(), snapshot.ID, "escreva 1", authors...); err == nil {
			t.Fatal("invalid author accepted")
		}
	}
	items, err := store.List(t.Context(), snapshot.ID, 20, 0)
	if err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
}
