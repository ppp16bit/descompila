package httpapi

import (
	"net/http"

	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/ppp16bit/descompila/backend/internal/progress"
)

type progressDTO struct {
	UserID  string           `json:"userId"`
	Summary progress.Summary `json:"summary"`
}

func RegisterProgress(mux *http.ServeMux, store *progress.SQLiteStore, accounts *identity.Service, options IdentityOptions) {
	auth := &identityHTTP{service: accounts, options: options}
	mux.HandleFunc("/api/me/progress", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		user, ok := auth.requiredUser(w, r)
		if !ok {
			return
		}
		if r.URL.RawQuery != "" {
			writeError(w, http.StatusBadRequest, "unexpected_query", "O resumo de progresso não aceita parâmetros.")
			return
		}
		summary, err := store.Personal(r.Context(), user.ID)
		if err != nil {
			writeInternalError(w)
			return
		}
		writeJSON(w, http.StatusOK, progressDTO{UserID: user.ID, Summary: summary})
	})
}
