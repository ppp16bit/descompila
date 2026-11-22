package httpapi

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"

	"github.com/ppp16bit/tcc-project/backend/internal/identity"
)

type profileResponse struct {
	UserID string `json:"userId"`
	identity.Profile
}

func RegisterProfile(mux *http.ServeMux, store *identity.SQLiteStore, accounts *identity.Service, options IdentityOptions) {
	auth := &identityHTTP{service: accounts, options: options}
	mux.HandleFunc("/api/me/profile", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodPut {
			methodNotAllowed(w, "GET, PUT")
			return
		}
		user, ok := auth.profileUser(w, r)
		if !ok {
			return
		}
		var profile identity.Profile
		var err error
		if r.Method == http.MethodPut {
			if !acceptsJSON(r) {
				writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie application/json.")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
			var payload struct {
				Name        *string `json:"name"`
				Description *string `json:"description"`
			}
			if err := decodeSingleJSON(r.Body, &payload); err != nil {
				writeDecodeError(w, err)
				return
			}
			if payload.Name == nil || payload.Description == nil {
				writeError(w, http.StatusBadRequest, "invalid_profile", "Informe um nome e uma descrição em texto.")
				return
			}
			profile, err = store.PutProfile(r.Context(), user.ID, *payload.Name, *payload.Description)
		} else {
			profile, err = store.GetProfile(r.Context(), user.ID)
		}
		switch {
		case errors.Is(err, identity.ErrProfileDescription):
			writeError(w, http.StatusBadRequest, "invalid_profile_description", "Use até 280 caracteres na descrição, sem caracteres de controle.")
		case err != nil:
			writeIdentityError(w, err)
		default:
			writeJSON(w, http.StatusOK, profileResponse{UserID: user.ID, Profile: profile})
		}
	})
	mux.HandleFunc("/api/me/profile/photo", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodPut {
			methodNotAllowed(w, "GET, PUT")
			return
		}
		user, ok := auth.profileUser(w, r)
		if !ok {
			return
		}
		if r.Method == http.MethodGet {
			data, mediaType, err := store.GetProfilePhoto(r.Context(), user.ID, r.URL.Query().Get("v"))
			switch {
			case errors.Is(err, identity.ErrProfilePhotoMissing):
				writeError(w, http.StatusNotFound, "profile_photo_not_found", "Foto de perfil indisponível.")
			case err != nil:
				writeInternalError(w)
			default:
				w.Header().Set("Content-Type", mediaType)
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
				_, _ = w.Write(data)
			}
			return
		}
		data, mediaType, ok := readProfilePhoto(w, r)
		if !ok {
			return
		}
		version, err := store.PutProfilePhoto(r.Context(), user.ID, mediaType, data)
		if err != nil {
			writeInternalError(w)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			UserID       string `json:"userId"`
			PhotoVersion string `json:"photoVersion"`
		}{user.ID, version})
	})
}

func (h *identityHTTP) profileUser(w http.ResponseWriter, r *http.Request) (*identity.User, bool) {
	user, ok := h.requiredUser(w, r)
	if !ok {
		return nil, false
	}
	if expected := r.Header.Get("X-Profile-Account"); expected != "" && expected != user.ID {
		writeError(w, http.StatusConflict, "profile_account_changed", "A conta da sessão mudou. Abra o perfil novamente.")
		return nil, false
	}
	return user, true
}

func readProfilePhoto(w http.ResponseWriter, r *http.Request) ([]byte, string, bool) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || (mediaType != "image/png" && mediaType != "image/jpeg" && mediaType != "image/webp") {
		writeError(w, http.StatusUnsupportedMediaType, "invalid_profile_photo", "Escolha uma imagem PNG, JPG ou WebP.")
		return nil, "", false
	}
	r.Body = http.MaxBytesReader(w, r.Body, identity.MaxProfilePhotoBytes)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "profile_photo_too_large", "Escolha uma imagem de até 2 MB.")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_profile_photo", "Não foi possível ler essa imagem.")
		}
		return nil, "", false
	}
	if http.DetectContentType(data) != mediaType {
		writeError(w, http.StatusBadRequest, "invalid_profile_photo", "Não foi possível abrir essa imagem. Tente outra.")
		return nil, "", false
	}
	if mediaType != "image/webp" {
		if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_profile_photo", "Não foi possível abrir essa imagem. Tente outra.")
			return nil, "", false
		}
	}
	return data, mediaType, true
}
