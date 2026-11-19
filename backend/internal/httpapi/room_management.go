package httpapi

import (
	"net/http"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
)

type roomMetadataDTO struct {
	Title       string     `json:"title"`
	OwnerUserID *string    `json:"ownerUserId"`
	State       string     `json:"state"`
	Reason      string     `json:"reason,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	ClosedAt    *time.Time `json:"closedAt"`
}

type roomRecordDTO struct {
	RoomID     string `json:"roomId"`
	InstanceID string `json:"instanceId"`
	roomMetadataDTO
}

func roomMetadata(value rooms.Record) roomMetadataDTO {
	return roomMetadataDTO{Title: value.Title, OwnerUserID: optionalUserID(value.OwnerUserID),
		State: value.State, Reason: value.Reason, CreatedAt: value.CreatedAt, ClosedAt: value.ClosedAt}
}

func roomRecord(value rooms.Record) roomRecordDTO {
	return roomRecordDTO{RoomID: value.ID, InstanceID: value.InstanceID, roomMetadataDTO: roomMetadata(value)}
}

// Reads can use a current participation (account binding still applies), or the
// responsible account alone for its persisted history after expiry/restart.
// A presented invalid bearer is never silently replaced by owner access.
func roomHistoryReader(w http.ResponseWriter, r *http.Request, accounts *identityHTTP, manager *rooms.Manager) (string, string, bool) {
	token := bearer(r)
	if r.Header.Get("Authorization") != "" {
		if token == "" {
			writeRoomError(w, rooms.ErrCredential)
			return "", "", false
		}
		user, _, ok := accounts.roomUser(w, r, manager, token)
		userID := ""
		if user != nil {
			userID = user.ID
		}
		return token, userID, ok
	}
	user, ok := accounts.requiredUser(w, r)
	if !ok {
		return "", "", false
	}
	return "", user.ID, true
}

func registerRoomManagement(mux *http.ServeMux, manager *rooms.Manager, accounts *identityHTTP) {
	mux.HandleFunc("/api/rooms/owned", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			methodNotAllowed(w, "GET")
			return
		}
		user, ok := accounts.requiredUser(w, r)
		if !ok {
			return
		}
		limit, offset, validation := listParameters(r.URL.Query())
		if validation != nil {
			writeError(w, validation.status, validation.code, validation.message)
			return
		}
		values, err := manager.OwnedRooms(r.Context(), user.ID, limit, offset)
		if err != nil {
			writeRoomError(w, err)
			return
		}
		items := make([]roomRecordDTO, 0, len(values))
		for _, value := range values {
			items = append(items, roomRecord(value))
		}
		writeJSON(w, 200, struct {
			Items  []roomRecordDTO `json:"items"`
			Limit  int             `json:"limit"`
			Offset int             `json:"offset"`
		}{items, limit, offset})
	})
	mux.HandleFunc("/api/rooms/{id}/close", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			methodNotAllowed(w, "POST")
			return
		}
		user, ok := accounts.requiredUser(w, r)
		if !ok {
			return
		}
		if r.ContentLength != 0 {
			writeError(w, 400, "invalid_request", "O encerramento não recebe corpo.")
			return
		}
		value, err := manager.CloseRoom(r.Context(), r.PathValue("id"), user.ID)
		if err != nil {
			writeRoomError(w, err)
			return
		}
		writeJSON(w, 200, roomRecord(value))
	})
	mux.HandleFunc("/api/rooms/{id}/history", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			methodNotAllowed(w, "GET")
			return
		}
		token, userID, ok := roomHistoryReader(w, r, accounts, manager)
		if !ok {
			return
		}
		limit, offset, validation := listParameters(r.URL.Query())
		if validation != nil {
			writeError(w, validation.status, validation.code, validation.message)
			return
		}
		values, err := manager.ExecutionHistory(r.Context(), r.PathValue("id"), token, userID, limit, offset)
		if err != nil {
			writeRoomError(w, err)
			return
		}
		items := make([]roomExecutionStatusDTO, 0, len(values))
		for _, value := range values {
			items = append(items, roomExecutionStatus(value))
		}
		writeJSON(w, 200, struct {
			Items  []roomExecutionStatusDTO `json:"items"`
			Limit  int                      `json:"limit"`
			Offset int                      `json:"offset"`
		}{items, limit, offset})
	})
}
