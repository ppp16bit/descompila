package httpapi

import (
	"errors"
	"io"
	"net/http"

	"github.com/ppp16bit/tcc-project/backend/internal/identity"
	"github.com/ppp16bit/tcc-project/backend/internal/layouts"
)

type layoutResponse struct {
	Context layouts.Context `json:"context"`
	layouts.Saved
}

func RegisterLayouts(mux *http.ServeMux, store *layouts.SQLiteStore, accounts *identity.Service, options IdentityOptions) {
	auth := &identityHTTP{service: accounts, options: options}
	mux.HandleFunc("/api/me/layouts/{context}", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodPut && r.Method != http.MethodDelete {
			methodNotAllowed(w, "GET, PUT, DELETE")
			return
		}
		user, ok := auth.requiredUser(w, r)
		if !ok {
			return
		}
		workspace := layouts.Context(r.PathValue("context"))
		if !workspace.Valid() {
			writeLayoutError(w, layouts.ErrContext)
			return
		}
		if r.URL.RawQuery != "" {
			writeError(w, http.StatusBadRequest, "invalid_request", "A rota de layout não recebe parâmetros de consulta.")
			return
		}
		var saved layouts.Saved
		var err error
		switch r.Method {
		case http.MethodGet:
			saved, err = store.Get(r.Context(), user.ID, workspace)
		case http.MethodPut:
			value, ok := readLayout(w, r)
			if !ok {
				return
			}
			saved, err = store.Put(r.Context(), user.ID, workspace, value)
		case http.MethodDelete:
			if r.ContentLength != 0 {
				writeError(w, http.StatusBadRequest, "invalid_request", "A restauração do layout não recebe corpo.")
				return
			}
			if err := store.Reset(r.Context(), user.ID, workspace); err != nil {
				writeLayoutError(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err != nil {
			writeLayoutError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, layoutResponse{Context: workspace, Saved: saved})
	})
}

func readLayout(w http.ResponseWriter, r *http.Request) (layouts.Layout, bool) {
	if !acceptsJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie application/json.")
		return layouts.Layout{}, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, layouts.MaxBytes)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "O layout excede o tamanho permitido.")
		} else {
			writeLayoutError(w, layouts.ErrInvalid)
		}
		return layouts.Layout{}, false
	}
	value, err := layouts.Decode(data)
	if err != nil {
		writeLayoutError(w, err)
		return layouts.Layout{}, false
	}
	return value, true
}

func writeLayoutError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, layouts.ErrContext):
		writeError(w, http.StatusNotFound, "layout_context_not_found", "Contexto de layout desconhecido.")
	case errors.Is(err, layouts.ErrVersion):
		writeError(w, http.StatusBadRequest, "unsupported_layout_version", "A versão desse layout não é suportada.")
	case errors.Is(err, layouts.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_layout", "Confira os painéis, a visibilidade e as proporções do layout.")
	default:
		writeInternalError(w)
	}
}
