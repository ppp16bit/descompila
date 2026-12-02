package httpapi

import (
	"net/http"
	"path/filepath"
	"reflect"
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

func TestPersonalProgressUsesSnapshotsAndSeparatesReviews(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "progress.db"))
	ana, a := h.account(t, "Ana", identity.RoleStudent)
	bia, b := h.account(t, "Bia", identity.RoleTeacher)
	guest := &http.Client{Timeout: 10 * time.Second}
	solved, unsolved, untouched := h.challenge(t), h.challenge(t), h.challenge(t)
	catalog := challenges.NewSQLite(h.db)
	for _, item := range []struct {
		challenge  challenges.Challenge
		difficulty challenges.Difficulty
	}{{solved, challenges.DifficultyMedium}, {unsolved, challenges.DifficultyHard}} {
		_, err := catalog.Update(t.Context(), item.challenge.ID, challenges.Values{
			Title: item.challenge.Title, Description: item.challenge.Description,
			InitialSource: item.challenge.InitialSource, Difficulty: item.difficulty, TestCases: item.challenge.TestCases,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	store := attempts.NewSQLite(h.db)

	first := submitForProgress(t, h, a, solved.ID, "escreva 10")
	submitForProgress(t, h, a, solved.ID, "escreva 10")
	if _, _, err := store.PutReview(t.Context(), first.ID, attempts.ReviewValues{
		ReviewerUserID: bia.ID, ReviewerName: bia.Name, Comment: "Revise a solução.", Verdict: attempts.VerdictNeedsRevision,
	}); err != nil {
		t.Fatal(err)
	}

	changed := challenges.Values{
		Title: "Caso atualizado", Description: solved.Description,
		TestCases: []challenges.TestCase{{Inputs: []string{}, ExpectedOutput: "20\n"}},
	}
	if _, err := catalog.Update(t.Context(), solved.ID, changed); err != nil {
		t.Fatal(err)
	}
	submitForProgress(t, h, a, solved.ID, "escreva 10")
	if _, err := catalog.SetStatus(t.Context(), solved.ID, challenges.StatusArchived); err != nil {
		t.Fatal(err)
	}

	wrong := submitForProgress(t, h, a, unsolved.ID, "escreva 7")
	if _, _, err := store.PutReview(t.Context(), wrong.ID, attempts.ReviewValues{
		ReviewerUserID: bia.ID, ReviewerName: bia.Name, Comment: "Parecer manual.", Verdict: attempts.VerdictApproved,
	}); err != nil {
		t.Fatal(err)
	}
	submitForProgress(t, h, b, unsolved.ID, "escreva 10")
	submitForProgress(t, h, guest, unsolved.ID, "escreva 10")

	// Only the store can produce partial states directly. Cover saved progress
	// with all cases passed before completion, and older empty snapshots.
	author := attempts.Author{UserID: ana.ID, Name: ana.Name}
	for _, state := range []attempts.State{attempts.StateRunning, attempts.StateInterrupted, attempts.StateFailed, attempts.StateCompleted} {
		snapshot := unsolved
		results := []attempts.CaseResult{{Index: 0, Status: attempts.CasePassed}}
		if state == attempts.StateCompleted {
			snapshot.TestCases = nil
			results = []attempts.CaseResult{}
		}
		value, err := store.Create(t.Context(), snapshot.ID, "escreva 10", author)
		if err != nil {
			t.Fatal(err)
		}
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

	const path = "/api/me/progress"
	h.call(t, guest, "GET", path, "", nil, 401)
	h.call(t, a, "GET", path, "", nil, 403, map[string]string{"Origin": "https://other.test"})
	for _, query := range []string{"?userId=" + ana.ID, "?classId=", "?classId=a&classId=b", "?after=0", "?limit=0", "?offset=-1"} {
		h.call(t, a, "GET", path+query, "", nil, 400)
	}
	page := decodeAuthorship[progress.PersonalPage](t, h.call(t, a, "GET", path, "", nil, 200))
	want := progress.Summary{ChallengeCount: 3, SolvedChallengeCount: 1,
		ByDifficulty: progress.DifficultySummary{
			Easy:   progress.DifficultyCounts{Total: 1},
			Medium: progress.DifficultyCounts{Total: 1, Solved: 1},
			Hard:   progress.DifficultyCounts{Total: 1},
		}, Counts: progress.Counts{
			AttemptCount: 8, CompletedAttemptCount: 5, PassedAttemptCount: 2, ApprovedReviewCount: 1, NeedsRevisionReviewCount: 1,
		}}
	if page.Summary != want || len(page.Items) != 3 || page.Limit != 20 || page.Offset != 0 {
		t.Fatal(page)
	}
	items := make(map[string]progress.Challenge)
	for _, item := range page.Items {
		items[item.ID] = item
	}
	if row := items[solved.ID]; !row.Solved || row.Difficulty != challenges.DifficultyMedium || row.Counts.PassedAttemptCount != 2 || row.Status != challenges.StatusArchived || row.Title != "Caso atualizado" || row.Counts.NeedsRevisionReviewCount != 1 {
		t.Fatal("historical snapshot or review changed resolution", row)
	}
	if row := items[unsolved.ID]; row.Solved || row.Difficulty != challenges.DifficultyHard || row.Counts.PassedAttemptCount != 0 || row.Counts.ApprovedReviewCount != 1 || row.Counts.AttemptCount != 5 {
		t.Fatal("unrelated attempt or manual approval changed resolution", row)
	}
	if row := items[untouched.ID]; row.ID != untouched.ID || row.Solved || row.Counts != (progress.Counts{}) {
		t.Fatal("unsolved challenge did not start at zero", row)
	}
	middle := decodeAuthorship[progress.PersonalPage](t, h.call(t, a, "GET", path+"?limit=1&offset=1", "", nil, 200))
	if middle.Summary != want || len(middle.Items) != 1 || !reflect.DeepEqual(middle.Items[0], page.Items[1]) {
		t.Fatal("pagination changed account totals", middle)
	}
	other := decodeAuthorship[progress.PersonalPage](t, h.call(t, b, "GET", path, "", nil, 200))
	if other.Summary.Counts != (progress.Counts{AttemptCount: 1, CompletedAttemptCount: 1, PassedAttemptCount: 1}) || other.Summary.SolvedChallengeCount != 1 || other.Summary.ByDifficulty.Hard.Solved != 1 {
		t.Fatal("other account saw Ana's attempts or reviews", other)
	}
}
