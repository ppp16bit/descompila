package httpapi

import (
	"net/http"

	caminho "github.com/ppp16bit/tcc-project"
	"github.com/ppp16bit/tcc-project/backend/internal/attempts"
	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
	"github.com/ppp16bit/tcc-project/backend/internal/execution"
	"github.com/ppp16bit/tcc-project/backend/internal/identity"
	"github.com/ppp16bit/tcc-project/backend/internal/programs"
)

const MaxRequestBytes = 128 << 10

type Server struct {
	execution  *execution.Service
	budget     *execution.Budget
	programs   programs.Store
	challenges challenges.Store
	attempts   attempts.Store
	evaluator  *attempts.Evaluator
	identity   *identityHTTP
}

func NewHandler(store programs.Store, challengeStores ...challenges.Store) http.Handler {
	var challengeStore challenges.Store
	if len(challengeStores) > 0 {
		challengeStore = challengeStores[0]
	}
	return newHandler(store, challengeStore, nil, nil, execution.NewBudget(execution.MaxConcurrentRuns))
}

func NewHandlerWithAttempts(programStore programs.Store, challengeStore challenges.Store, attemptStore attempts.Store) http.Handler {
	return newHandler(programStore, challengeStore, attemptStore, nil, execution.NewBudget(execution.MaxConcurrentRuns))
}

func NewHandlerWithIdentity(programStore programs.Store, challengeStore challenges.Store, attemptStore attempts.Store, accounts *identity.Service, options IdentityOptions, budget *execution.Budget) http.Handler {
	return newHandler(programStore, challengeStore, attemptStore, &identityHTTP{service: accounts, options: options}, budget)
}

func newHandler(programStore programs.Store, challengeStore challenges.Store, attemptStore attempts.Store, accounts *identityHTTP, budget *execution.Budget) http.Handler {
	executionService := execution.NewService(func(event caminho.Event) (any, error) { return mapEvent(event), nil })
	server := &Server{execution: executionService, budget: budget, programs: programStore, challenges: challengeStore,
		attempts: attemptStore, evaluator: attempts.NewEvaluator(executionService), identity: accounts}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/execute", server.executeRoute)
	mux.HandleFunc("/api/programs", server.programsCollection)
	mux.HandleFunc("/api/programs/{id}", server.programByID)
	mux.HandleFunc("/api/challenges", server.challengesCollection)
	mux.HandleFunc("/api/challenges/{id}", server.challengeByID)
	mux.HandleFunc("/api/challenges/{id}/evaluate", server.evaluateChallenge)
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
