package attempts

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/database"
)

func openAttemptStores(t *testing.T) (*database.SQLite, *SQLiteStore, *challenges.SQLiteStore, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "caminho.db")
	db, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	return db, NewSQLite(db), challenges.NewSQLite(db), path
}

func createSnapshot(t *testing.T, store *challenges.SQLiteStore) challenges.Challenge {
	t.Helper()
	created, err := store.Create(t.Context(), challenges.Values{Title: "Dobro", Description: "Calcule.", InitialSource: "",
		TestCases: []challenges.TestCase{{Inputs: []string{"5"}, ExpectedOutput: "10\n"}, {Inputs: []string{"8"}, ExpectedOutput: "16\n"}}})
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func TestSQLiteAttemptPersistsSnapshotResultsAndSurvivesReopen(t *testing.T) {
	db, store, challengeStore, path := openAttemptStores(t)
	snapshot := createSnapshot(t, challengeStore)
	created, err := store.Create(t.Context(), snapshot.ID, "escreva 10")
	if err != nil {
		t.Fatal(err)
	}
	progress := []CaseResult{{Index: 0, Status: CasePassed, Output: "10\n"}}
	if err := store.SaveProgress(t.Context(), created.ID, progress, 1); err != nil {
		t.Fatal(err)
	}
	completed, err := store.Complete(t.Context(), created.ID, Completion{State: StateCompleted, Results: progress, PassedCount: 1})
	if err != nil || completed.CompletedAt == nil {
		t.Fatalf("completed=%+v err=%v", completed, err)
	}
	for _, query := range []string{
		`UPDATE challenges SET title = 'Alterado' WHERE id = ?`,
		`UPDATE challenge_test_cases SET expected_output = '0' WHERE challenge_id = ?`,
	} {
		if _, err := db.SQL().ExecContext(t.Context(), query, snapshot.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := NewSQLite(reopened).Get(t.Context(), created.ID)
	if err != nil || got.Source != created.Source || !reflect.DeepEqual(got.Snapshot, snapshot) || !reflect.DeepEqual(got.Results, progress) {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	items, err := NewSQLite(reopened).List(t.Context(), snapshot.ID, 20, 0)
	if err != nil || len(items) != 1 || items[0].ID != created.ID || items[0].PassedCount != 1 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
}

func TestSQLiteInterruptRunningPreservesProgressAndMarksRemainder(t *testing.T) {
	db, store, challengeStore, _ := openAttemptStores(t)
	defer db.Close()
	snapshot := createSnapshot(t, challengeStore)
	created, err := store.Create(t.Context(), snapshot.ID, "escreva 10")
	if err != nil {
		t.Fatal(err)
	}
	first := []CaseResult{{Index: 0, Status: CasePassed, Output: "10\n"}}
	if err := store.SaveProgress(t.Context(), created.ID, first, 1); err != nil {
		t.Fatal(err)
	}
	count, err := store.InterruptRunning(t.Context(), "server_restarted")
	if err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	got, err := store.Get(t.Context(), created.ID)
	if err != nil || got.State != StateInterrupted || got.InterruptionReason != "server_restarted" || got.CompletedAt == nil || len(got.Results) != 2 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if got.Results[0].Status != CasePassed || got.Results[1].Status != CaseNotRun || got.Results[1].Error == nil || got.Results[1].Error.Code != "server_restarted" {
		t.Fatalf("results=%+v", got.Results)
	}
	count, err = store.InterruptRunning(t.Context(), "server_restarted")
	if err != nil || count != 0 {
		t.Fatalf("second count=%d err=%v", count, err)
	}
}

func TestSQLiteAttemptMissing(t *testing.T) {
	db, store, _, _ := openAttemptStores(t)
	defer db.Close()
	if _, err := store.Get(t.Context(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
}
