package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/execution"
	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
)

type roomInputsDTO struct {
	Revision uint64   `json:"revision"`
	Inputs   []string `json:"inputs"`
}
type roomExecutionStatusDTO struct {
	ID                 string     `json:"id"`
	State              string     `json:"state"`
	ParticipantID      string     `json:"participantId"`
	ParticipantName    string     `json:"participantName"`
	UserID             *string    `json:"userId"`
	CreatedAt          time.Time  `json:"createdAt"`
	FinishedAt         *time.Time `json:"finishedAt"`
	CancellationReason string     `json:"cancellationReason,omitempty"`
}
type roomExecutionSnapshotDTO struct {
	Source         string   `json:"source"`
	SourceHash     string   `json:"sourceHash"`
	Inputs         []string `json:"inputs"`
	InputsRevision uint64   `json:"inputsRevision"`
}
type roomExecutionDTO struct {
	Status   roomExecutionStatusDTO   `json:"status"`
	Snapshot roomExecutionSnapshotDTO `json:"snapshot"`
	Result   *executeResponse         `json:"result"`
}

func roomExecutionStatus(status rooms.ExecutionStatus) roomExecutionStatusDTO {
	return roomExecutionStatusDTO{ID: status.ID, State: status.State, ParticipantID: status.ParticipantID,
		ParticipantName: status.ParticipantName, UserID: optionalUserID(status.UserID), CreatedAt: status.CreatedAt,
		FinishedAt: status.FinishedAt, CancellationReason: status.CancellationReason}
}

func readRoomJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	if !acceptsJSON(r) {
		writeError(w, 415, "unsupported_media_type", "Envie application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBytes)
	if err := decodeSingleJSON(r.Body, target); err != nil {
		writeDecodeError(w, err)
		return false
	}
	return true
}

func registerRoomExecution(mux *http.ServeMux, manager *rooms.Manager, service *execution.Service, accountHandlers ...*identityHTTP) {
	var accounts *identityHTTP
	if len(accountHandlers) > 0 {
		accounts = accountHandlers[0]
	}
	mux.HandleFunc("/api/rooms/{id}/inputs", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if _, _, ok := accounts.roomUser(w, r, manager, bearer(r)); !ok {
				return
			}
			value, err := manager.GetInputs(r.PathValue("id"), bearer(r))
			if err != nil {
				writeRoomError(w, err)
				return
			}
			writeJSON(w, 200, roomInputsDTO{value.Revision, value.Values})
		case http.MethodPut:
			var request struct {
				Revision *uint64         `json:"revision"`
				Inputs   json.RawMessage `json:"inputs"`
			}
			if !readRoomJSON(w, r, &request) {
				return
			}
			if request.Revision == nil || len(request.Inputs) == 0 {
				writeError(w, 400, "invalid_request", "Informe revision e inputs.")
				return
			}
			values, validation := decodeInputs(request.Inputs)
			if validation != nil {
				writeError(w, validation.status, validation.code, validation.message)
				return
			}
			if _, _, ok := accounts.roomUser(w, r, manager, bearer(r)); !ok {
				return
			}
			value, err := manager.UpdateInputs(r.PathValue("id"), bearer(r), *request.Revision, values)
			if err != nil {
				writeRoomError(w, err)
				return
			}
			writeJSON(w, 200, roomInputsDTO{value.Revision, value.Values})
		default:
			methodNotAllowed(w, "GET, PUT")
		}
	})
	mux.HandleFunc("/api/rooms/{id}/executions", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if _, _, ok := accounts.roomUser(w, r, manager, bearer(r)); !ok {
				return
			}
			status, err := manager.CurrentExecution(r.PathValue("id"), bearer(r))
			if err != nil {
				writeRoomError(w, err)
				return
			}
			var current *roomExecutionStatusDTO
			if status != nil {
				value := roomExecutionStatus(*status)
				current = &value
			}
			writeJSON(w, 200, struct {
				Execution *roomExecutionStatusDTO `json:"execution"`
			}{current})
		case http.MethodPost:
			var request struct {
				ExpectedSource *string `json:"expectedSource"`
				InputsRevision *uint64 `json:"inputsRevision"`
			}
			if !readRoomJSON(w, r, &request) {
				return
			}
			if request.ExpectedSource == nil || request.InputsRevision == nil {
				writeError(w, 400, "invalid_request", "Informe expectedSource e inputsRevision.")
				return
			}
			if len(*request.ExpectedSource) > execution.MaxSourceBytes {
				writeRoomError(w, rooms.ErrSourceLimit)
				return
			}
			if _, _, ok := accounts.roomUser(w, r, manager, bearer(r)); !ok {
				return
			}
			status, err := manager.StartExecution(r.PathValue("id"), bearer(r), *request.ExpectedSource, *request.InputsRevision, service.Execute)
			if err != nil {
				writeRoomError(w, err)
				return
			}
			w.Header().Set("Location", "/api/rooms/"+r.PathValue("id")+"/executions/"+status.ID)
			writeJSON(w, 202, roomExecutionStatus(status))
		default:
			methodNotAllowed(w, "GET, POST")
		}
	})
	mux.HandleFunc("/api/rooms/{id}/executions/{executionId}", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, "GET")
			return
		}
		token, userID, ok := roomHistoryReader(w, r, accounts, manager)
		if !ok {
			return
		}
		var value rooms.RoomExecution
		var err error
		if token != "" {
			value, err = manager.GetExecution(r.PathValue("id"), token, r.PathValue("executionId"))
		} else {
			value, err = manager.OwnedExecution(r.Context(), r.PathValue("id"), userID, r.PathValue("executionId"))
		}
		if err != nil {
			writeRoomError(w, err)
			return
		}
		var result *executeResponse
		if value.Result != nil {
			response := executionResponse(*value.Result)
			result = &response
		}
		writeJSON(w, 200, roomExecutionDTO{roomExecutionStatus(value.Status), roomExecutionSnapshotDTO{
			value.Snapshot.Source, value.Snapshot.SourceHash, value.Snapshot.Inputs, value.Snapshot.InputsRevision,
		}, result})
	})
	mux.HandleFunc("/api/rooms/{id}/executions/{executionId}/continue", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		var request struct {
			Value *string `json:"value"`
		}
		if !readRoomJSON(w, r, &request) {
			return
		}
		if request.Value == nil {
			writeError(w, 400, "invalid_request", "Informe a entrada no campo value.")
			return
		}
		token := bearer(r)
		if _, _, ok := accounts.roomUser(w, r, manager, token); !ok {
			return
		}
		id := r.PathValue("id")
		status, inputs, err := manager.ContinueExecution(id, token, r.PathValue("executionId"), *request.Value, service.Execute)
		if err != nil {
			writeRoomError(w, err)
			return
		}
		w.Header().Set("Location", "/api/rooms/"+id+"/executions/"+status.ID)
		writeJSON(w, 202, struct {
			Execution roomExecutionStatusDTO `json:"execution"`
			Inputs    roomInputsDTO          `json:"inputs"`
		}{roomExecutionStatus(status), roomInputsDTO{inputs.Revision, inputs.Values}})
	})
	mux.HandleFunc("/api/rooms/{id}/executions/{executionId}/cancel", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		if _, _, ok := accounts.roomUser(w, r, manager, bearer(r)); !ok {
			return
		}
		if r.ContentLength != 0 {
			writeError(w, 400, "invalid_request", "O cancelamento não recebe corpo.")
			return
		}
		status, err := manager.CancelExecution(r.PathValue("id"), bearer(r), r.PathValue("executionId"))
		if err != nil {
			writeRoomError(w, err)
			return
		}
		writeJSON(w, 200, roomExecutionStatus(status))
	})
}
