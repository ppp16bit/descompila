package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
)

type roomMessageDTO struct {
	ID              string    `json:"id"`
	RoomID          string    `json:"roomId"`
	Sequence        uint64    `json:"sequence"`
	ParticipantID   string    `json:"participantId"`
	ParticipantName string    `json:"participantName"`
	UserID          *string   `json:"userId"`
	ClientMessageID string    `json:"clientMessageId"`
	Text            string    `json:"text"`
	CreatedAt       time.Time `json:"createdAt"`
}

func roomMessage(value rooms.Message) roomMessageDTO {
	return roomMessageDTO{ID: value.ID, RoomID: value.RoomID, Sequence: value.Sequence, ParticipantID: value.ParticipantID,
		ParticipantName: value.ParticipantName, UserID: optionalUserID(value.UserID), ClientMessageID: value.ClientMessageID, Text: value.Text, CreatedAt: value.CreatedAt}
}

func registerRoomMessages(mux *http.ServeMux, manager *rooms.Manager, accounts *identityHTTP) {
	mux.HandleFunc("/api/rooms/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		switch r.Method {
		case http.MethodPost:
			var request *struct {
				ClientMessageID *string `json:"clientMessageId"`
				Text            *string `json:"text"`
			}
			if !acceptsJSON(r) {
				writeError(w, 415, "unsupported_media_type", "Envie application/json.")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
			if err := decodeSingleJSON(r.Body, &request); err != nil {
				var tooLarge *http.MaxBytesError
				if errors.As(err, &tooLarge) {
					writeError(w, 413, "request_too_large", "A mensagem excede o limite de 32768 bytes por requisição.")
					return
				}
				writeDecodeError(w, err)
				return
			}
			if request == nil || request.ClientMessageID == nil || request.Text == nil {
				writeError(w, 400, "invalid_request", "Informe clientMessageId e text como texto.")
				return
			}
			user, _, ok := accounts.roomUser(w, r, manager, bearer(r))
			if !ok {
				return
			}
			userID := ""
			if user != nil {
				userID = user.ID
			}
			value, duplicate, err := manager.SendMessage(r.Context(), r.PathValue("id"), bearer(r), userID, *request.ClientMessageID, *request.Text)
			if err != nil {
				if r.Context().Err() == nil {
					writeMessageError(w, err)
				}
				return
			}
			status := http.StatusCreated
			if duplicate {
				status = http.StatusOK
			}
			writeJSON(w, status, struct {
				Message   roomMessageDTO `json:"message"`
				Duplicate bool           `json:"duplicate"`
			}{roomMessage(value), duplicate})
		case http.MethodGet:
			readRoomMessages(w, r, manager, accounts)
		default:
			methodNotAllowed(w, "GET, POST")
		}
	})
}

func messageParameters(r *http.Request) (uint64, int, int, error) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return 0, 0, 0, rooms.ErrMessageCursor
	}
	for key, v := range values {
		if len(v) != 1 || (key != "after" && key != "limit" && key != "wait") {
			return 0, 0, 0, rooms.ErrMessageCursor
		}
		if v[0] == "" {
			return 0, 0, 0, rooms.ErrMessageCursor
		}
		for _, c := range v[0] {
			if c < '0' || c > '9' {
				return 0, 0, 0, rooms.ErrMessageCursor
			}
		}
	}
	after := uint64(0)
	limit, wait := 20, 0
	if values.Has("after") {
		v, err := strconv.ParseUint(values.Get("after"), 10, 64)
		if err != nil || v > rooms.MaxRoomMessages {
			return 0, 0, 0, rooms.ErrMessageCursor
		}
		after = v
	}
	if values.Has("limit") {
		v, err := strconv.Atoi(values.Get("limit"))
		if err != nil || v < 1 || v > 100 {
			return 0, 0, 0, rooms.ErrMessageCursor
		}
		limit = v
	}
	if values.Has("wait") {
		v, err := strconv.Atoi(values.Get("wait"))
		if err != nil || v < 0 || v > 20 {
			return 0, 0, 0, rooms.ErrMessageCursor
		}
		wait = v
	}
	return after, limit, wait, nil
}

// Long polling uses the same canonical collection and cursor, not a second
// delivery model. It owns no background worker and all timers stop on return.
func readRoomMessages(w http.ResponseWriter, r *http.Request, manager *rooms.Manager, accounts *identityHTTP) {
	after, limit, wait, err := messageParameters(r)
	if err != nil {
		writeMessageError(w, err)
		return
	}
	var ticks <-chan time.Time
	var timeout <-chan time.Time
	if wait > 0 {
		token, userID, ok := roomHistoryReader(w, r, accounts, manager)
		if !ok {
			return
		}
		if token == "" {
			writeMessageError(w, rooms.ErrMessageWait)
			return
		}
		release, err := manager.AcquireMessageWait(r.PathValue("id"), token, userID)
		if err != nil {
			writeMessageError(w, err)
			return
		}
		defer release()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		timer := time.NewTimer(time.Duration(wait) * time.Second)
		defer timer.Stop()
		ticks, timeout = ticker.C, timer.C
	}
	timedOut := false
	for {
		if r.Context().Err() != nil {
			return
		}
		token, userID, ok := roomHistoryReader(w, r, accounts, manager)
		if !ok {
			return
		}
		page, changed, err := manager.ReadMessages(r.Context(), r.PathValue("id"), token, userID, after, limit, wait > 0)
		if err != nil {
			if r.Context().Err() == nil {
				writeMessageError(w, err)
			}
			return
		}
		if len(page.Items) > 0 || wait == 0 || timedOut {
			// A session or class membership may have changed during the SQL read.
			if _, _, ok := roomHistoryReader(w, r, accounts, manager); !ok {
				return
			}
			if wait > 0 {
				if err := manager.CheckLiveAccess(r.PathValue("id"), token); err != nil {
					writeMessageError(w, err)
					return
				}
			}
			items := make([]roomMessageDTO, 0, len(page.Items))
			for _, item := range page.Items {
				items = append(items, roomMessage(item))
			}
			writeJSON(w, 200, struct {
				Items     []roomMessageDTO `json:"items"`
				NextAfter uint64           `json:"nextAfter"`
				HasMore   bool             `json:"hasMore"`
			}{items, page.NextAfter, page.HasMore})
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-changed:
		case <-ticks:
		case <-timeout:
			timedOut = true
		}
	}
}

func writeMessageError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, rooms.ErrMessageText):
		writeError(w, 400, "invalid_message_text", "Use texto não vazio com até 4000 caracteres, sem caracteres de controle.")
	case errors.Is(err, rooms.ErrMessageID):
		writeError(w, 400, "invalid_client_message_id", "Use uma chave de envio com 16 a 64 letras ASCII, números, hífen ou sublinhado.")
	case errors.Is(err, rooms.ErrMessageCursor):
		writeError(w, 400, "invalid_message_pagination", "Use after válido, limit de 1 a 100 e wait de 0 a 20 segundos.")
	case errors.Is(err, rooms.ErrMessageWait):
		writeError(w, 400, "message_wait_requires_participation", "A espera de novas mensagens exige uma participação em sala aberta.")
	case errors.Is(err, rooms.ErrMessageConflict):
		writeError(w, 409, "message_id_conflict", "Esta chave de envio já foi utilizada para outro texto.")
	case errors.Is(err, rooms.ErrMessageLimit):
		writeError(w, 409, "room_message_limit_reached", "Esta sala atingiu o limite de mensagens e aceita somente consulta do histórico.")
	case errors.Is(err, rooms.ErrMessageRateLimit):
		w.Header().Set("Retry-After", "1")
		writeError(w, 429, "message_rate_exceeded", "Aguarde um momento antes de enviar outra mensagem.")
	case errors.Is(err, rooms.ErrMessageWaitLimit):
		w.Header().Set("Retry-After", "1")
		writeError(w, 429, "message_wait_limit_exceeded", "Já há consultas de mensagens em espera. Encerre a anterior antes de tentar novamente.")
	default:
		writeRoomError(w, err)
	}
}
