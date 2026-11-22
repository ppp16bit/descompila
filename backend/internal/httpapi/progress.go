package httpapi

import (
	"net/http"
	"net/url"

	"github.com/ppp16bit/tcc-project/backend/internal/identity"
	"github.com/ppp16bit/tcc-project/backend/internal/progress"
)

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
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_pagination", "Use parâmetros de consulta válidos.")
			return
		}
		limit, offset, validation := listParameters(query)
		if validation != nil {
			writeError(w, validation.status, validation.code, validation.message)
			return
		}
		page, err := store.Personal(r.Context(), user.ID, limit, offset)
		if err != nil {
			writeInternalError(w)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			UserID string `json:"userId"`
			progress.PersonalPage
		}{user.ID, page})
	})
}
