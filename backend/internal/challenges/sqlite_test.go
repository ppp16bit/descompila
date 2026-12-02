package challenges

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/database"
)

func openTestStore(t *testing.T) (*database.SQLite, *SQLiteStore, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "caminho.db")
	db, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, NewSQLite(db), path
}

func sampleValues() Values {
	return Values{Title: "Soma", Description: "  Some os números.\n世界  ", InitialSource: "var total = ", TestCases: []TestCase{
		{Inputs: []string{"", "  2  ", "á\nβ"}, ExpectedOutput: "2\n"},
		{Inputs: []string{}, ExpectedOutput: ""},
	}}
}

func TestSQLiteCreateGetAndPersistence(t *testing.T) {
	db, store, path := openTestStore(t)
	values := sampleValues()
	created, err := store.Create(t.Context(), values)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Status != StatusActive || created.CreatedAt.IsZero() || !created.CreatedAt.Equal(created.UpdatedAt) || !reflect.DeepEqual(created.TestCases, values.TestCases) {
		t.Fatalf("created=%+v", created)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopenedDB, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopenedDB.Close()
	got, err := NewSQLite(reopenedDB).Get(t.Context(), created.ID)
	if err != nil || !reflect.DeepEqual(got, created) {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

func TestSQLiteListUpdateAndStatus(t *testing.T) {
	_, store, _ := openTestStore(t)
	base := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return base }
	first, err := store.Create(t.Context(), sampleValues())
	if err != nil {
		t.Fatal(err)
	}
	secondValues := sampleValues()
	secondValues.Title = "Outro"
	second, err := store.Create(t.Context(), secondValues)
	if err != nil {
		t.Fatal(err)
	}
	page, err := store.List(t.Context(), StatusActive, 1, 1)
	if err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].TestCaseCount != 2 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	updatedAt := base.Add(time.Minute)
	store.now = func() time.Time { return updatedAt }
	newValues := Values{Title: "Editado", Description: "Novo", InitialSource: "escreva 2", TestCases: []TestCase{{Inputs: []string{"x"}, ExpectedOutput: "novo\n"}}}
	updated, err := store.Update(t.Context(), first.ID, newValues)
	if err != nil || updated.ID != first.ID || updated.Status != StatusActive || !updated.CreatedAt.Equal(first.CreatedAt) || !updated.UpdatedAt.Equal(updatedAt) || !reflect.DeepEqual(updated.TestCases, newValues.TestCases) {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	archivedAt := updatedAt.Add(time.Minute)
	store.now = func() time.Time { return archivedAt }
	archived, err := store.SetStatus(t.Context(), first.ID, StatusArchived)
	if err != nil || archived.Status != StatusArchived || !archived.UpdatedAt.Equal(archivedAt) {
		t.Fatalf("archived=%+v err=%v", archived, err)
	}
	store.now = func() time.Time { panic("same status must not request a timestamp") }
	repeated, err := store.SetStatus(t.Context(), first.ID, StatusArchived)
	if err != nil || !repeated.UpdatedAt.Equal(archivedAt) {
		t.Fatalf("repeated=%+v err=%v", repeated, err)
	}
	archivedPage, _ := store.List(t.Context(), StatusArchived, 20, 0)
	allPage, _ := store.List(t.Context(), "", 20, 0)
	if archivedPage.Total != 1 || len(archivedPage.Items) != 1 || archivedPage.Items[0].ID != first.ID || allPage.Total != 2 || len(allPage.Items) != 2 {
		t.Fatalf("archived=%+v all=%+v second=%s", archivedPage, allPage, second.ID)
	}
	store.now = func() time.Time { return archivedAt.Add(time.Minute) }
	reactivated, err := store.SetStatus(t.Context(), first.ID, StatusActive)
	if err != nil || reactivated.Status != StatusActive {
		t.Fatalf("reactivated=%+v err=%v", reactivated, err)
	}
}

func TestSQLiteUpdateRollsBackChallengeAndCases(t *testing.T) {
	_, store, _ := openTestStore(t)
	created, err := store.Create(t.Context(), sampleValues())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`CREATE TRIGGER reject_test_case BEFORE INSERT ON challenge_test_cases
        WHEN NEW.expected_output = 'FAIL' BEGIN SELECT RAISE(ABORT, 'forced failure'); END`); err != nil {
		t.Fatal(err)
	}
	values := Values{Title: "Should rollback", Description: "Changed", InitialSource: "changed", TestCases: []TestCase{
		{Inputs: []string{"accepted first"}, ExpectedOutput: "ok"},
		{Inputs: []string{"rejected second"}, ExpectedOutput: "FAIL"},
	}}
	if _, err := store.Update(t.Context(), created.ID, values); err == nil {
		t.Fatal("expected forced insertion failure")
	}
	got, err := store.Get(t.Context(), created.ID)
	if err != nil || !reflect.DeepEqual(got, created) {
		t.Fatalf("partial update persisted: got=%+v err=%v", got, err)
	}
}

func TestCatalogOrderAndIllustrationsSurviveRename(t *testing.T) {
	_, store, _ := openTestStore(t)
	sumValues := Values{Title: "Somando dois números", Description: "Escreva a soma.",
		TestCases: []TestCase{{Inputs: []string{"2", "3"}, ExpectedOutput: "5\n"}}}
	sum, err := store.Create(t.Context(), sumValues)
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.Create(t.Context(), sampleValues())
	if err != nil {
		t.Fatal(err)
	}
	hello, err := store.Create(t.Context(), Values{Title: "Olá, mundo", Description: "Escreva a mensagem.",
		TestCases: []TestCase{{ExpectedOutput: "Olá, mundo\n"}}})
	if err != nil {
		t.Fatal(err)
	}
	sumValues.Title = "Soma de duas entradas"
	renamed, err := store.Update(t.Context(), sum.ID, sumValues)
	if err != nil {
		t.Fatal(err)
	}
	if got := renamed.Examples[0].Expression; !reflect.DeepEqual(got, []string{"2", "+", "3", "=", "5"}) {
		t.Fatalf("renamed illustration: %v", got)
	}
	for offset, want := range []string{hello.ID, sum.ID, other.ID} {
		page, err := store.List(t.Context(), StatusActive, 1, offset)
		if err != nil || page.Total != 3 || len(page.Items) != 1 || page.Items[0].ID != want {
			t.Fatalf("offset=%d page=%+v err=%v", offset, page, err)
		}
	}
	sumValues.TestCases[0].ExpectedOutput = "7\n"
	changed, err := store.Update(t.Context(), sum.ID, sumValues)
	if err != nil || changed.Examples[0].Expression != nil {
		t.Fatalf("changed cases kept outdated illustration: %+v %v", changed.Examples, err)
	}
}

func TestSQLiteMissingChallenge(t *testing.T) {
	_, store, _ := openTestStore(t)
	for name, operation := range map[string]func() error{
		"get":    func() error { _, err := store.Get(t.Context(), "missing"); return err },
		"update": func() error { _, err := store.Update(t.Context(), "missing", sampleValues()); return err },
		"status": func() error { _, err := store.SetStatus(t.Context(), "missing", StatusArchived); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if err := operation(); !errors.Is(err, ErrNotFound) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestCatalogSyncUpdatesByStableKeyAndArchivesWithoutLosingHistory(t *testing.T) {
	_, store, _ := openTestStore(t)
	ctx := t.Context()
	legacy, err := store.Create(ctx, sampleValues())
	if err != nil {
		t.Fatal(err)
	}
	oldValues := sampleValues()
	oldValues.Title = "Somando dois números"
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	original, err := store.Create(ctx, oldValues)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	duplicate, err := store.Create(ctx, oldValues)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `INSERT INTO attempts
        (id, challenge_id, source, snapshot_json, state, results_json, passed_count, total_count,
         interruption_reason, created_at, completed_at)
        VALUES ('prior-attempt', ?, 'escreva 2', ?, 'completed', '[]', 1, 2, '', ?, ?)`,
		original.ID, string(snapshot), formatTime(now), formatTime(now)); err != nil {
		t.Fatal(err)
	}

	entries := []catalogEntry{
		{Key: "sum", Status: StatusActive, Values: versionedValues("Soma revisada")},
		{Key: "new_case", Status: StatusActive, Values: versionedValues("Novo desafio")},
	}
	entries[0].Difficulty = DifficultyEasy
	entries[1].Difficulty = DifficultyMedium
	apply := func() {
		t.Helper()
		data, err := json.Marshal(entries)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.syncCatalog(ctx, data); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(time.Minute)
	apply()
	updated, err := store.Get(ctx, original.ID)
	if err != nil || updated.Title != entries[0].Title || !reflect.DeepEqual(updated.TestCases, entries[0].TestCases) {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	archivedDuplicate, err := store.Get(ctx, duplicate.ID)
	if err != nil || archivedDuplicate.Status != StatusArchived || archivedDuplicate.Title != duplicate.Title {
		t.Fatalf("duplicate=%+v err=%v", archivedDuplicate, err)
	}
	beforeRepeat, err := store.List(ctx, StatusActive, 20, 0)
	if err != nil || beforeRepeat.Total != 2 || beforeRepeat.Items[1].Title != "Novo desafio" {
		t.Fatalf("active=%+v err=%v", beforeRepeat, err)
	}
	now = now.Add(time.Minute)
	apply()
	afterRepeat, err := store.List(ctx, StatusActive, 20, 0)
	if err != nil || !reflect.DeepEqual(beforeRepeat, afterRepeat) {
		t.Fatalf("repeat changed catalog: before=%+v after=%+v err=%v", beforeRepeat, afterRepeat, err)
	}

	entries[0].Status = StatusArchived
	apply()
	archived, err := store.Get(ctx, original.ID)
	if err != nil || archived.Status != StatusArchived || archived.Title != updated.Title {
		t.Fatalf("archived=%+v err=%v", archived, err)
	}
	page, err := store.List(ctx, StatusActive, 20, 0)
	if err != nil || page.Total != 1 {
		t.Fatalf("active=%+v err=%v", page, err)
	}
	got, err := store.Get(ctx, legacy.ID)
	legacy.Status, legacy.UpdatedAt = StatusArchived, updated.UpdatedAt
	if err != nil || !reflect.DeepEqual(got, legacy) {
		t.Fatalf("legacy=%+v err=%v", got, err)
	}
	var challengeID, savedSnapshot string
	if err := store.db.QueryRowContext(ctx, "SELECT challenge_id, snapshot_json FROM attempts WHERE id = 'prior-attempt'").
		Scan(&challengeID, &savedSnapshot); err != nil || challengeID != original.ID || savedSnapshot != string(snapshot) {
		t.Fatalf("attempt no longer has its original snapshot: id=%q err=%v", challengeID, err)
	}
}

func TestSQLiteGetUsesConsistentSnapshotDuringUpdate(t *testing.T) {
	_, store, _ := openTestStore(t)
	created, err := store.Create(t.Context(), versionedValues("initial"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	for round := 0; round < 32; round++ {
		oldMarker := "old-" + strconv.Itoa(round)
		newMarker := "new-" + strconv.Itoa(round)
		if _, err := store.Update(ctx, created.ID, versionedValues(oldMarker)); err != nil {
			t.Fatal(err)
		}
		held, err := store.db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		baseWaits := store.db.Stats().WaitCount
		reads := make(chan challengeResult, 1)
		go func() {
			challenge, err := store.Get(ctx, created.ID)
			reads <- challengeResult{challenge: challenge, err: err}
		}()
		waitForWaitCount(t, store.db, baseWaits+1)
		updates := make(chan error, 1)
		go func() {
			_, err := store.Update(ctx, created.ID, versionedValues(newMarker))
			updates <- err
		}()
		waitForWaitCount(t, store.db, baseWaits+2)
		if err := held.Close(); err != nil {
			t.Fatal(err)
		}
		read := awaitChallengeResult(t, reads)
		if read.err != nil {
			t.Fatal(read.err)
		}
		if err := awaitError(t, updates); err != nil {
			t.Fatal(err)
		}
		assertVersionedChallenge(t, read.challenge)
	}
}

func TestSQLiteGetReleasesConnectionAfterMissingAndCancellation(t *testing.T) {
	_, store, _ := openTestStore(t)
	if _, err := store.Get(t.Context(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing err=%v", err)
	}
	assertDatabaseAvailable(t, store.db)

	held, err := store.db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	baseWaits := store.db.Stats().WaitCount
	result := make(chan error, 1)
	go func() {
		_, err := store.Get(ctx, "missing")
		result <- err
	}()
	waitForWaitCount(t, store.db, baseWaits+1)
	cancel()
	if err := awaitError(t, result); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled err=%v", err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	assertDatabaseAvailable(t, store.db)
}

type challengeResult struct {
	challenge Challenge
	err       error
}

func versionedValues(marker string) Values {
	return Values{Title: marker, Description: marker, InitialSource: marker, TestCases: []TestCase{
		{Inputs: []string{marker + "-input-1"}, ExpectedOutput: marker + "-output-1"},
		{Inputs: []string{marker + "-input-2"}, ExpectedOutput: marker + "-output-2"},
	}}
}

func assertVersionedChallenge(t *testing.T, challenge Challenge) {
	t.Helper()
	marker := challenge.Title
	if challenge.Description != marker || challenge.InitialSource != marker || len(challenge.TestCases) != 2 {
		t.Fatalf("mixed challenge: %+v", challenge)
	}
	for index, testCase := range challenge.TestCases {
		position := strconv.Itoa(index + 1)
		if !reflect.DeepEqual(testCase.Inputs, []string{marker + "-input-" + position}) || testCase.ExpectedOutput != marker+"-output-"+position {
			t.Fatalf("mixed or reordered challenge: %+v", challenge)
		}
	}
}

func waitForWaitCount(t *testing.T, db *sql.DB, want int64) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for db.Stats().WaitCount < want {
		if time.Now().After(deadline) {
			t.Fatalf("connection wait count did not reach %d: %+v", want, db.Stats())
		}
		runtime.Gosched()
	}
}

func awaitChallengeResult(t *testing.T, results <-chan challengeResult) challengeResult {
	t.Helper()
	select {
	case result := <-results:
		return result
	case <-time.After(10 * time.Second):
		t.Fatal("challenge operation did not finish")
		return challengeResult{}
	}
}

func awaitError(t *testing.T, results <-chan error) error {
	t.Helper()
	select {
	case err := <-results:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("database operation did not finish")
		return nil
	}
}

func assertDatabaseAvailable(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("database connection was not released: %v", err)
	}
}
