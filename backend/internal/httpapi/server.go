package httpapi

import (
	"net/http"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/ppp16bit/descompila/backend/internal/programs"
	caminho "github.com/ppp16bit/descompila/caminho"
)

const MaxRequestBytes = 128 << 10

type Server struct {
	execution   execution.Runner
	budget      *execution.Budget
	checker     execution.SourceChecker
	checkBudget *execution.Budget
	programs    programs.Store
	challenges  challenges.Store
	attempts    attempts.Store
	evaluator   *attempts.Evaluator
	identity    *identityHTTP
}

func NewHandler(store programs.Store, challengeStores ...challenges.Store) http.Handler {
	var challengeStore challenges.Store
	if len(challengeStores) > 0 {
		challengeStore = challengeStores[0]
	}
	return newHandler(store, challengeStore, nil, nil, execution.NewBudget(execution.MaxConcurrentRuns), NewLocalRunner())
}

func NewHandlerWithAttempts(programStore programs.Store, challengeStore challenges.Store, attemptStore attempts.Store) http.Handler {
	return newHandler(programStore, challengeStore, attemptStore, nil, execution.NewBudget(execution.MaxConcurrentRuns), NewLocalRunner())
}

func NewHandlerWithIdentity(programStore programs.Store, challengeStore challenges.Store, attemptStore attempts.Store, accounts *identity.Service, options IdentityOptions, budget *execution.Budget) http.Handler {
	return NewHandlerWithRunner(programStore, challengeStore, attemptStore, accounts, options, budget, NewLocalRunner())
}

func NewHandlerWithRunner(programStore programs.Store, challengeStore challenges.Store, attemptStore attempts.Store, accounts *identity.Service, options IdentityOptions, budget *execution.Budget, runner execution.Runner) http.Handler {
	return newHandler(programStore, challengeStore, attemptStore, &identityHTTP{service: accounts, options: options}, budget, runner)
}

func NewLocalRunner() *execution.Service {
	return execution.NewService(func(event caminho.Event) (any, error) { return mapEvent(event), nil })
}

func newHandler(programStore programs.Store, challengeStore challenges.Store, attemptStore attempts.Store, accounts *identityHTTP, budget *execution.Budget, runner execution.Runner) http.Handler {
	checker, _ := runner.(execution.SourceChecker)
	server := &Server{execution: runner, budget: budget, programs: programStore, challenges: challengeStore,
		attempts: attemptStore, evaluator: attempts.NewEvaluator(runner), identity: accounts,
		checker: checker, checkBudget: execution.NewBudget(1)}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/execute", server.executeRoute)
	mux.HandleFunc("POST /api/check", server.checkSource)
	if accounts == nil || !accounts.options.PublicDeployment {
		mux.HandleFunc("/api/programs", server.programsCollection)
		mux.HandleFunc("/api/programs/{id}", server.programByID)
	}
	mux.HandleFunc("/api/challenges", server.challengesCollection)
	mux.HandleFunc("/api/challenges/{id}", server.challengeByID)
	mux.HandleFunc("/api/challenges/{id}/evaluate", server.evaluateChallenge)
	mux.HandleFunc("POST /api/free/evaluate", server.evaluateFree)
	mux.HandleFunc("/api/challenges/{id}/attempts", server.challengeAttempts)
	mux.HandleFunc("/api/attempts/{id}", server.attemptByID)
	mux.HandleFunc("/api/attempts/{id}/review", server.attemptReview)
	return mux
}

func (s *Server) executeRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	s.execute(w, r)
}
