package httpapi

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/rooms"
)

const attachmentTransferTimeout = 2 * time.Minute

func registerRoomAttachments(mux *http.ServeMux, manager *rooms.Manager, accounts *identityHTTP) {
	if accounts == nil {
		accounts = &identityHTTP{}
	}
	// Bound the number of in-flight binary buffers in addition to the stored-file quota.
	transfers := make(chan struct{}, 4)
	mux.Handle("/api/rooms/{id}/attachments/{attachmentID}", accounts.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut && r.Method != http.MethodGet && r.Method != http.MethodDelete {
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
		id, attachmentID := r.PathValue("id"), r.PathValue("attachmentID")
		if r.Method == http.MethodDelete {
			if err := manager.RemoveAttachment(id, token, userID, attachmentID); err != nil {
				writeAttachmentError(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}

		mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if r.Method == http.MethodGet || mediaType != "application/json" {
			select {
			case transfers <- struct{}{}:
				defer func() { <-transfers }()
				deadline := time.Now().Add(attachmentTransferTimeout)
				controller := http.NewResponseController(w)
				_ = controller.SetWriteDeadline(deadline)
				if r.Method == http.MethodPut {
					_ = controller.SetReadDeadline(deadline)
				}
			default:
				w.Header().Set("Retry-After", "1")
				writeError(w, http.StatusTooManyRequests, "attachment_transfer_busy", "Há transferências em andamento. Tente novamente em instantes.")
				return
			}
		}
		if r.Method == http.MethodGet {
			name, mediaType, data, err := manager.AttachmentFile(id, token, userID, attachmentID)
			if err != nil {
				writeAttachmentError(w, err)
				return
			}
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
			writeRoomMedia(w, mediaType, data)
			return
		}

		upload := rooms.AttachmentUpload{ID: attachmentID, MediaType: mediaType}
		if mediaType == "application/json" {
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			var link struct {
				URL string `json:"url"`
			}
			if err := decodeSingleJSON(r.Body, &link); err != nil {
				writeDecodeError(w, err)
				return
			}
			upload.URL = link.URL
		} else {
			name, err := url.PathUnescape(r.Header.Get("X-Attachment-Name"))
			if err != nil || name == "" {
				writeAttachmentError(w, rooms.ErrAttachmentInvalid)
				return
			}
			data, ok := readRoomMedia(w, r, rooms.MaxAttachmentBytes, fmt.Sprintf("Escolha um arquivo de até %d MB.", rooms.MaxAttachmentBytes>>20))
			if !ok {
				return
			}
			upload.Name = name
			upload.Data = data
		}
		if err := manager.PutAttachment(id, token, userID, upload); err != nil {
			writeAttachmentError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})))
}

func readRoomMedia(w http.ResponseWriter, r *http.Request, limit int64, limitMessage string) ([]byte, bool) {
	if r.ContentLength > limit {
		writeError(w, http.StatusRequestEntityTooLarge, "room_media_too_large", limitMessage)
		return nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	data, err := io.ReadAll(r.Body)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "room_media_too_large", limitMessage)
	case err != nil:
		writeError(w, http.StatusBadRequest, "invalid_room_media", "Não foi possível ler o arquivo.")
	default:
		return data, true
	}
	return nil, false
}

func writeRoomMedia(w http.ResponseWriter, mediaType string, data []byte) {
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	_, _ = w.Write(data)
}

func writeAttachmentError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, rooms.ErrAttachmentInvalid):
		writeError(w, http.StatusBadRequest, "invalid_attachment", "Escolha uma imagem PNG, JPG, WebP, GIF, um PDF ou um link HTTP ou HTTPS válido.")
	case errors.Is(err, rooms.ErrAttachmentLimit):
		writeError(w, http.StatusConflict, "attachment_limit", "O limite de espaço ou de anexos foi atingido. Remova um anexo antes de enviar outro.")
	case errors.Is(err, rooms.ErrAttachmentNotFound):
		writeError(w, http.StatusNotFound, "attachment_not_found", "Este arquivo já não está disponível na sala.")
	case errors.Is(err, rooms.ErrAttachmentForbidden):
		writeError(w, http.StatusForbidden, "attachment_removal_forbidden", "Apenas quem enviou o anexo ou criou a sala pode removê-lo.")
	case errors.Is(err, rooms.ErrAttachmentConflict):
		writeError(w, http.StatusConflict, "attachment_id_conflict", "Selecione o arquivo novamente para enviar um novo anexo.")
	default:
		writeRoomError(w, err)
	}
}
