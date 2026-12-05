package httpapi

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/ppp16bit/descompila/backend/internal/progress"
)

func submitForProgress(t *testing.T, h *authorshipAPI, client *http.Client, challengeID, source string) attemptDTO {
	t.Helper()
	return decodeAuthorship[attemptDTO](t, h.call(t, client, "POST", "/api/challenges/"+challengeID+"/attempts", "", map[string]string{"source": source}, 201))
}

func TestPersonalProgressUsesCompletedSnapshotsAndSessionAccount(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "progress.db"))
	ana, a := h.account(t, "Ana", identity.RoleStudent)
	bia, b := h.account(t, "Bia", identity.RoleTeacher)
	guest := &http.Client{Timeout: 10 * time.Second}
	solved, unsolved := h.challenge(t), h.challenge(t)
	h.challenge(t)
	for _, item := range []struct {
		id         string
		difficulty challenges.Difficulty
	}{{solved.ID, challenges.DifficultyMedium}, {unsolved.ID, challenges.DifficultyHard}} {
		if _, err := h.db.SQL().ExecContext(t.Context(), "UPDATE challenges SET difficulty = ? WHERE id = ?", item.difficulty, item.id); err != nil {
			t.Fatal(err)
		}
	}
	store := attempts.NewSQLite(h.db)

	// Historical manual reviews do not change the automatic result.
	insertLegacyReview := func(attemptID, verdict string) {
		t.Helper()
		_, err := h.db.SQL().ExecContext(t.Context(), `INSERT INTO attempt_reviews
			(attempt_id, reviewer_name, comment, verdict, created_at, updated_at, reviewer_user_id)
			VALUES (?, ?, 'Parecer histórico', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, ?)`, attemptID, bia.Name, verdict, bia.ID)
		if err != nil {
			t.Fatal(err)
		}
	}

	first := submitForProgress(t, h, a, solved.ID, "escreva 10")
	submitForProgress(t, h, a, solved.ID, "escreva 10")
	insertLegacyReview(first.ID, "needs_revision")

	if _, err := h.db.SQL().ExecContext(t.Context(), "UPDATE challenge_test_cases SET expected_output = ? WHERE challenge_id = ?", "20\n", solved.ID); err != nil {
		t.Fatal(err)
	}
	if later := submitForProgress(t, h, a, solved.ID, "escreva 10"); later.PassedCount != 0 {
		t.Fatal("updated catalog case did not fail", later)
	}
	if _, err := h.db.SQL().ExecContext(t.Context(), "UPDATE challenges SET status = 'archived' WHERE id = ?", solved.ID); err != nil {
		t.Fatal(err)
	}

	wrong := submitForProgress(t, h, a, unsolved.ID, "escreva 7")
	insertLegacyReview(wrong.ID, "approved")
	submitForProgress(t, h, b, unsolved.ID, "escreva 10")
	submitForProgress(t, h, guest, unsolved.ID, "escreva 10")

	// A passing case is insufficient until the entire attempt is completed.
	author := attempts.Author{UserID: ana.ID, Name: ana.Name}
	for _, state := range []attempts.State{attempts.StateRunning, attempts.StateInterrupted, attempts.StateFailed} {
		value, err := store.Create(t.Context(), unsolved.ID, "escreva 10", author)
		if err != nil {
			t.Fatal(err)
		}
		results := []attempts.CaseResult{{Index: 0, Status: attempts.CasePassed}}
		if state == attempts.StateRunning {
			if err := store.SaveProgress(t.Context(), value.ID, results, len(results)); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if _, err := store.Complete(t.Context(), value.ID, attempts.Completion{State: state, PassedCount: len(results), Results: results}); err != nil {
			t.Fatal(err)
		}
	}

	// Reproduce a completed historical attempt with an empty snapshot.
	if _, err := h.db.SQL().ExecContext(t.Context(), "DELETE FROM challenge_test_cases WHERE challenge_id = ?", unsolved.ID); err != nil {
		t.Fatal(err)
	}
	empty, err := store.Create(t.Context(), unsolved.ID, "", author)
	if err != nil || empty.TotalCount != 0 {
		t.Fatalf("expected empty snapshot: %+v, %v", empty, err)
	}
	if _, err := store.Complete(t.Context(), empty.ID, attempts.Completion{State: attempts.StateCompleted, Results: []attempts.CaseResult{}}); err != nil {
		t.Fatal(err)
	}

	const path = "/api/me/progress"
	h.call(t, guest, "GET", path, "", nil, 401)
	h.call(t, a, "GET", path, "", nil, 403, map[string]string{"Origin": "https://other.test"})
	for _, query := range []string{"?userId=" + ana.ID, "?classId=", "?classId=a&classId=b", "?after=0", "?limit=1", "?offset=1"} {
		h.call(t, a, "GET", path+query, "", nil, 400)
	}
	response := h.call(t, a, "GET", path, "", nil, 200)
	want := progressDTO{UserID: ana.ID, Summary: progress.Summary{
		ChallengeCount: 3, SolvedChallengeCount: 1,
		ByDifficulty: progress.DifficultySummary{
			Easy:   progress.DifficultyCounts{Total: 1},
			Medium: progress.DifficultyCounts{Total: 1, Solved: 1},
			Hard:   progress.DifficultyCounts{Total: 1},
		},
	}}
	if got := decodeAuthorship[progressDTO](t, response); got != want {
		t.Fatalf("Ana's progress: got %+v, want %+v", got, want)
	}
	fields := decodeAuthorship[map[string]json.RawMessage](t, response)
	if len(fields) != 2 || len(decodeAuthorship[map[string]json.RawMessage](t, fields["summary"])) != 3 {
		t.Fatalf("unexpected progress fields: %s", response)
	}
	other := decodeAuthorship[progressDTO](t, h.call(t, b, "GET", path, "", nil, 200))
	want.UserID = bia.ID
	want.Summary.ByDifficulty.Medium.Solved = 0
	want.Summary.ByDifficulty.Hard.Solved = 1
	if other != want {
		t.Fatalf("Bia's progress: got %+v, want %+v", other, want)
	}
}
