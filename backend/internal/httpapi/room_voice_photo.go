package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/ppp16bit/descompila/backend/internal/rooms"
)

func registerRoomVoicePhotos(mux *http.ServeMux, manager *rooms.Manager, accounts *identityHTTP) {
	mux.Handle("/api/rooms/{id}/voice/{peerID}/photo", accounts.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodPut && r.Method != http.MethodDelete {
			methodNotAllowed(w, "GET, PUT, DELETE")
			return
		}
		token := bearer(r)
		user, _, ok := accounts.roomUser(w, r, manager, token)
		if !ok {
			return
		}
		userID := ""
		if user != nil {
			userID = user.ID
		}
		id, peerID := r.PathValue("id"), r.PathValue("peerID")
		if r.Method == http.MethodGet {
			data, err := manager.VoicePhoto(id, token, userID, peerID)
			if err != nil {
				writeVoicePhotoError(w, err)
				return
			}
			writeRoomMedia(w, "image/png", data)
			return
		}

		revision, err := strconv.ParseUint(r.URL.Query().Get("revision"), 10, 53)
		if err != nil || revision == 0 {
			writeVoicePhotoError(w, rooms.ErrVoicePhotoInvalid)
			return
		}
		var data []byte
		if r.Method == http.MethodPut {
			if r.Header.Get("Content-Type") != "image/png" {
				writeVoicePhotoError(w, rooms.ErrVoicePhotoInvalid)
				return
			}
			var read bool
			data, read = readRoomMedia(w, r, rooms.MaxVoicePhotoBytes, "A imagem da chamada excede o tamanho permitido.")
			if !read {
				return
			}
			if len(data) == 0 {
				writeVoicePhotoError(w, rooms.ErrVoicePhotoInvalid)
				return
			}
		}
		if err := manager.SetVoicePhoto(id, token, userID, peerID, revision, data); err != nil {
			writeVoicePhotoError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})))
}

func writeVoicePhotoError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, rooms.ErrVoicePhotoInvalid):
		writeError(w, http.StatusBadRequest, "invalid_voice_photo", "A foto da chamada é inválida.")
	case errors.Is(err, rooms.ErrVoicePhotoForbidden):
		writeError(w, http.StatusForbidden, "voice_photo_forbidden", "Entre na chamada para acessar as fotos dos participantes.")
	case errors.Is(err, rooms.ErrVoicePhotoMissing):
		writeError(w, http.StatusNotFound, "voice_photo_not_found", "Esta foto já não está disponível na chamada.")
	default:
		writeRoomError(w, err)
	}
}
