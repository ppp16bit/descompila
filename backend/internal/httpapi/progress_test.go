package httpapi

import (
	"net/http"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/attempts"
	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
	"github.com/ppp16bit/tcc-project/backend/internal/identity"
	"github.com/ppp16bit/tcc-project/backend/internal/progress"
)

func submitForProgress(t *testing.T, h *authorshipAPI, client *http.Client, challengeID, source string) attemptDTO {
	t.Helper()
	return decodeAuthorship[attemptDTO](t, h.call(t, client, "POST", "/api/challenges/"+challengeID+"/attempts", "", map[string]string{"source": source}, 201))
}

func TestPersonalProgressUsesSnapshotsAndSeparatesReviews(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "progress.db"))
	ana, a := h.account(t, "Ana", identity.RoleStudent)
	_, b := h.account(t, "Bia", identity.RoleTeacher)
	guest := &http.Client{Timeout: 10 * time.Second}
	solved, unsolved, untouched := h.challenge(t), h.challenge(t), h.challenge(t)

	first := submitForProgress(t, h, a, solved.ID, "exiba 10")
	submitForProgress(t, h, a, solved.ID, "exiba 10")
	h.call(t, b, "PUT", "/api/attempts/"+first.ID+"/review", "", map[string]string{"comment": "Revise a solução.", "verdict": "needs_revision"}, 201)

	changed := map[string]any{
		"title": "Caso atualizado", "description": solved.Description, "initialSource": "",
		"testCases": []map[string]any{{"inputs": []string{}, "expectedOutput": "20\n"}},
	}
	h.call(t, a, "PUT", "/api/challenges/"+solved.ID, "", changed, 200)
	submitForProgress(t, h, a, solved.ID, "exiba 10")
	h.call(t, a, "PATCH", "/api/challenges/"+solved.ID+"/status", "", map[string]string{"status": "archived"}, 200)

	wrong := submitForProgress(t, h, a, unsolved.ID, "exiba 7")
	h.call(t, b, "PUT", "/api/attempts/"+wrong.ID+"/review", "", map[string]string{"comment": "Parecer manual.", "verdict": "approved"}, 201)
	submitForProgress(t, h, b, unsolved.ID, "exiba 10")
	submitForProgress(t, h, guest, unsolved.ID, "exiba 10")

	// Only the store can produce partial states directly. Cover saved progress
	// with all cases passed before completion, and older empty snapshots.
	store := attempts.NewSQLite(h.db)
	author := attempts.Author{UserID: ana.ID, Name: ana.Name}
	for _, state := range []attempts.State{attempts.StateRunning, attempts.StateInterrupted, attempts.StateFailed, attempts.StateCompleted} {
		snapshot := unsolved
		results := []attempts.CaseResult{{Index: 0, Status: attempts.CasePassed}}
		if state == attempts.StateCompleted {
			snapshot.TestCases = nil
			results = []attempts.CaseResult{}
		}
		value, err := store.Create(t.Context(), snapshot, "exiba 10", author)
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
	want := progress.Summary{ChallengeCount: 3, SolvedChallengeCount: 1, Counts: progress.Counts{
		AttemptCount: 8, CompletedAttemptCount: 5, PassedAttemptCount: 2, ApprovedReviewCount: 1, NeedsRevisionReviewCount: 1,
	}}
	if page.Summary != want || len(page.Items) != 3 || page.Limit != 20 || page.Offset != 0 {
		t.Fatal(page)
	}
	items := make(map[string]progress.Challenge)
	for _, item := range page.Items {
		items[item.ID] = item
	}
	if row := items[solved.ID]; !row.Solved || row.Counts.PassedAttemptCount != 2 || row.Status != challenges.StatusArchived || row.Title != "Caso atualizado" || row.Counts.NeedsRevisionReviewCount != 1 {
		t.Fatal("historical snapshot or review changed resolution", row)
	}
	if row := items[unsolved.ID]; row.Solved || row.Counts.PassedAttemptCount != 0 || row.Counts.ApprovedReviewCount != 1 || row.Counts.AttemptCount != 5 {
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
	if other.Summary.Counts != (progress.Counts{AttemptCount: 1, CompletedAttemptCount: 1, PassedAttemptCount: 1}) || other.Summary.SolvedChallengeCount != 1 {
		t.Fatal("other account saw Ana's attempts or reviews", other)
	}
}
