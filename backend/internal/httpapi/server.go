package httpapi

import (
	"net/http"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/identity"
	caminho "github.com/ppp16bit/descompila/caminho"
)

const MaxRequestBytes = 128 << 10

type Server struct {
	execution  execution.Runner
	budget     *execution.Budget
	checks     sourceChecks
	challenges challenges.Store
	attempts   attempts.Store
	evaluator  *attempts.Evaluator
	identity   *identityHTTP
}

func NewHandler(challengeStore challenges.Store) http.Handler {
	return newHandler(challengeStore, nil, nil, execution.NewBudget(execution.MaxConcurrentRuns), NewLocalRunner())
}

func NewHandlerWithAttempts(challengeStore challenges.Store, attemptStore attempts.Store) http.Handler {
	return newHandler(challengeStore, attemptStore, nil, execution.NewBudget(execution.MaxConcurrentRuns), NewLocalRunner())
}

func NewHandlerWithIdentity(challengeStore challenges.Store, attemptStore attempts.Store, accounts *identity.Service, options IdentityOptions, budget *execution.Budget) http.Handler {
	return NewHandlerWithRunner(challengeStore, attemptStore, accounts, options, budget, NewLocalRunner())
}

func NewHandlerWithRunner(challengeStore challenges.Store, attemptStore attempts.Store, accounts *identity.Service, options IdentityOptions, budget *execution.Budget, runner execution.Runner) http.Handler {
	return newHandler(challengeStore, attemptStore, &identityHTTP{service: accounts, options: options}, budget, runner)
}

func NewLocalRunner() *execution.Service {
	return execution.NewService(func(event caminho.Event) (any, error) { return mapEvent(event), nil })
}

func newHandler(challengeStore challenges.Store, attemptStore attempts.Store, accounts *identityHTTP, budget *execution.Budget, runner execution.Runner) http.Handler {
	checker, _ := runner.(execution.SourceChecker)
	server := &Server{execution: runner, budget: budget, challenges: challengeStore,
		attempts: attemptStore, evaluator: attempts.NewEvaluator(runner), identity: accounts,
		checks: sourceChecks{checker: checker}}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/execute", server.executeRoute)
	mux.HandleFunc("POST /api/check", server.checkSource)
	mux.HandleFunc("/api/challenges", server.challengesCollection)
	mux.HandleFunc("/api/challenges/{id}", server.challengeByID)
	mux.HandleFunc("/api/challenges/{id}/evaluate", server.evaluateChallenge)
	mux.HandleFunc("/api/challenges/{id}/attempts", server.challengeAttempts)
	mux.HandleFunc("/api/attempts/{id}", server.attemptByID)
	return mux
}

func (s *Server) executeRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	s.execute(w, r)
}
