package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ppp16bit/tcc-project/backend/internal/attempts"
	"github.com/ppp16bit/tcc-project/backend/internal/execution"
	"github.com/ppp16bit/tcc-project/backend/internal/httpapi"
	"github.com/ppp16bit/tcc-project/backend/internal/programs"
)

type controlledAttemptStore struct {
	attempts.Store
	progress func(context.Context, string, []attempts.CaseResult, int) error
	complete func(context.Context, string, attempts.Completion) (attempts.Attempt, error)
	id       string
}

func (s *controlledAttemptStore) SaveProgress(ctx context.Context, id string, results []attempts.CaseResult, passed int) error {
	s.id = id
	if s.progress != nil {
		return s.progress(ctx, id, results, passed)
	}
	return s.Store.SaveProgress(ctx, id, results, passed)
}

func (s *controlledAttemptStore) Complete(ctx context.Context, id string, completion attempts.Completion) (attempts.Attempt, error) {
	if s.complete != nil {
		return s.complete(ctx, id, completion)
	}
	return s.Store.Complete(ctx, id, completion)
}

func TestAttemptHTTPPersistenceAndCancellationBoundary(t *testing.T) {
	for _, mode := range []string{"before_progress", "during_progress", "after_commit", "progress_failure", "completion_failure"} {
		t.Run(mode, func(t *testing.T) {
			_, db, challengesStore := newAttemptsHandler(t, filepath.Join(t.TempDir(), "db.sqlite"))
			defer db.Close()
			challenge := createEvaluationChallenge(t, challengesStore)
			base := attempts.NewSQLite(db)
			store := &controlledAttemptStore{Store: base}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			store.progress = func(ctx context.Context, id string, results []attempts.CaseResult, passed int) error {
				if len(results) == 2 && mode == "before_progress" {
					cancel()
				}
				if mode == "progress_failure" {
					return errors.New("failure")
				}
				if err := base.SaveProgress(ctx, id, results, passed); err != nil {
					return err
				}
				if len(results) == 2 && mode == "during_progress" {
					cancel()
				}
				return nil
			}
			store.complete = func(ctx context.Context, id string, completion attempts.Completion) (attempts.Attempt, error) {
				if mode == "completion_failure" {
					return attempts.Attempt{}, errors.New("failure")
				}
				result, err := base.Complete(ctx, id, completion)
				if mode == "after_commit" {
					cancel()
				}
				return result, err
			}
			handler := httpapi.NewHandlerWithAttempts(programs.NewSQLite(db), challengesStore, store)
			request := httptest.NewRequest(http.MethodPost, "/api/challenges/"+challenge.ID+"/attempts", strings.NewReader(`{"source":"var valor: numero\nleia valor\nexiba valor * 2"}`)).WithContext(ctx)
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			got, err := base.Get(t.Context(), store.id)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "before_progress", "during_progress":
				if response.Code != 408 || got.State != attempts.StateInterrupted || got.InterruptionReason != "cancelled" || got.PassedCount != 2 || len(got.Results) != 2 {
					t.Fatalf("status=%d attempt=%+v", response.Code, got)
				}
			case "after_commit":
				if response.Code != 201 || got.State != attempts.StateCompleted || got.PassedCount != 2 {
					t.Fatalf("status=%d attempt=%+v", response.Code, got)
				}
			case "progress_failure":
				if response.Code != 500 || got.State != attempts.StateInterrupted || got.InterruptionReason != "persistence_error" {
					t.Fatalf("status=%d attempt=%+v", response.Code, got)
				}
			case "completion_failure":
				if response.Code != 500 || got.State != attempts.StateRunning || got.PassedCount != 2 || len(got.Results) != 2 {
					t.Fatalf("status=%d attempt=%+v", response.Code, got)
				}
			}
		})
	}
}

func TestChallengeEvaluationsAreInterruptedWhenWorkerIsUnavailable(t *testing.T) {
	dir := t.TempDir()
	_, db, challengesStore := newAttemptsHandler(t, filepath.Join(dir, "db.sqlite"))
	defer db.Close()
	challenge := createEvaluationChallenge(t, challengesStore)
	store := attempts.NewSQLite(db)
	runner := execution.NewRemoteRunner(filepath.Join(dir, "worker.sock"))
	handler := httpapi.NewHandlerWithRunner(programs.NewSQLite(db), challengesStore, store, nil,
		httpapi.IdentityOptions{}, execution.NewBudget(1), runner)

	for _, route := range []string{"evaluate", "attempts"} {
		t.Run(route, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/challenges/"+challenge.ID+"/"+route,
				strings.NewReader(`{"source":"exiba 1"}`))
			req.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if body := response.Body.String(); response.Code != http.StatusServiceUnavailable ||
				!strings.Contains(body, `"state":"interrupted"`) ||
				!strings.Contains(body, `"interruptionReason":"execution_unavailable"`) {
				t.Fatalf("unexpected evaluation response: %d %s", response.Code, body)
			}
			if route == "attempts" {
				id := strings.TrimPrefix(response.Header().Get("Location"), "/api/attempts/")
				got, err := store.Get(t.Context(), id)
				if err != nil || got.State != attempts.StateInterrupted || len(got.Results) != len(challenge.TestCases) {
					t.Fatalf("unexpected saved attempt: %+v (%v)", got, err)
				}
				for _, result := range got.Results {
					if result.Status != attempts.CaseNotRun {
						t.Fatalf("unexpected case status: %s", result.Status)
					}
				}
			}
		})
	}
}
