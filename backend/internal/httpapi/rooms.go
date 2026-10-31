package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/gorilla/websocket"
	caminho "github.com/ppp16bit/tcc-project"
	"github.com/ppp16bit/tcc-project/backend/internal/execution"
	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
)

type roomIdentityDTO struct {
	RoomID     string `json:"roomId"`
	AccessCode string `json:"accessCode"`
	InstanceID string `json:"instanceId"`
}
type membershipDTO struct {
	RoomID        string `json:"roomId"`
	InstanceID    string `json:"instanceId"`
	ParticipantID string `json:"participantId"`
	ResumeToken   string `json:"resumeToken"`
	Name          string `json:"name"`
	Color         string `json:"color"`
}
type participantDTO struct {
	ParticipantID string `json:"participantId"`
	Name          string `json:"name"`
	Color         string `json:"color"`
	Connected     bool   `json:"connected"`
	ConnectionID  string `json:"connectionId,omitempty"`
}

func RegisterRooms(mux *http.ServeMux, manager *rooms.Manager) {
	registerRoomExecution(mux, manager, execution.NewService(func(event caminho.Event) (any, error) { return mapEvent(event), nil }))
	mux.HandleFunc("/api/rooms", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		// No client-controlled room identity or initial content.
		if r.ContentLength != 0 {
			writeError(w, 400, "invalid_request", "A criação de sala não recebe corpo.")
			return
		}
		identity, err := manager.Create()
		if err != nil {
			writeRoomError(w, err)
			return
		}
		w.Header().Set("Location", "/api/rooms/"+identity.RoomID)
		writeJSON(w, 201, roomIdentityDTO{identity.RoomID, identity.AccessCode, identity.InstanceID})
	})
	mux.HandleFunc("/api/rooms/join", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		if !acceptsJSON(r) {
			writeError(w, 415, "unsupported_media_type", "Envie application/json.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var request struct {
			AccessCode *string `json:"accessCode"`
			Name       *string `json:"name"`
		}
		if err := decodeSingleJSON(r.Body, &request); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeError(w, 413, "request_too_large", fmt.Sprintf("A requisição excede o limite de %d bytes.", 4096))
				return
			}
			writeDecodeError(w, err)
			return
		}
		if request.AccessCode == nil || request.Name == nil {
			writeError(w, 400, "invalid_request", "Informe accessCode e name como texto.")
			return
		}
		membership, err := manager.Join(*request.AccessCode, *request.Name)
		if err != nil {
			writeRoomError(w, err)
			return
		}
		writeJSON(w, 200, membershipDTO{membership.RoomID, membership.InstanceID, membership.ParticipantID, membership.ResumeToken, membership.Name, membership.Color})
	})
	mux.HandleFunc("/api/rooms/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, "GET")
			return
		}
		state, err := manager.Get(r.PathValue("id"), bearer(r))
		if err != nil {
			writeRoomError(w, err)
			return
		}
		participants := make([]participantDTO, 0, len(state.Participants))
		for _, p := range state.Participants {
			participants = append(participants, participantDTO{p.ID, p.Name, p.Color, p.Connected, p.ConnectionID})
		}
		sort.Slice(participants, func(i, j int) bool { return participants[i].ParticipantID < participants[j].ParticipantID })
		writeJSON(w, 200, struct {
			roomIdentityDTO
			Participants []participantDTO `json:"participants"`
			Source       string           `json:"source"`
		}{roomIdentityDTO{state.RoomID, state.AccessCode, state.InstanceID}, participants, state.Source})
	})
	mux.HandleFunc("/api/rooms/{id}/leave", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		if err := manager.Leave(r.PathValue("id"), bearer(r)); err != nil {
			writeRoomError(w, err)
			return
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("/api/rooms-sync/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, "GET")
			return
		}
		var token string
		var clientID uint64
		valid := false
		for _, p := range websocket.Subprotocols(r) {
			if p == "caminho-room-v1" {
				valid = true
			}
			if strings.HasPrefix(p, "resume.") {
				token = strings.TrimPrefix(p, "resume.")
			}
			if strings.HasPrefix(p, "client.") {
				clientID, _ = strconv.ParseUint(strings.TrimPrefix(p, "client."), 10, 53)
			}
		}
		if !valid || token == "" || clientID == 0 {
			writeRoomError(w, rooms.ErrCredential)
			return
		}
		// Admission precedes Upgrade and every byte of CRDT processing.
		connection, err := manager.Connect(r.PathValue("id"), token, clientID)
		if err != nil {
			writeRoomError(w, err)
			return
		}
		defer manager.Release(connection)
		ServeCollaborationSocket(w, r, connection.Document, connection.Peer, true)
	})
}
func bearer(r *http.Request) string {
	value := r.Header.Get("Authorization")
	if strings.HasPrefix(value, "Bearer ") {
		return strings.TrimPrefix(value, "Bearer ")
	}
	return ""
}
func writeRoomError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, rooms.ErrInputsConflict):
		writeError(w, 409, "inputs_revision_conflict", "As entradas foram alteradas. Recarregue a versão compartilhada antes de salvar ou executar.")
	case errors.Is(err, rooms.ErrSourceConflict):
		writeError(w, 409, "source_conflict", "O código local difere do estado aceito no Go. Aguarde a sincronização e tente novamente.")
	case errors.Is(err, rooms.ErrExecutionActive):
		writeError(w, 409, "execution_active", "Já existe uma execução ativa ou cancelando nesta sala.")
	case errors.Is(err, rooms.ErrExecutionNotFound):
		writeError(w, 404, "room_execution_not_found", "A execução não é a atual ou a última execução desta sala.")
	case errors.Is(err, rooms.ErrSourceLimit):
		writeError(w, 413, "source_too_large", "O código excede o limite de 65536 bytes.")
	case errors.Is(err, rooms.ErrInvalidInputs):
		writeError(w, 400, "invalid_inputs", "As entradas devem conter texto UTF-8 válido.")
	case errors.Is(err, rooms.ErrNotFound):
		writeError(w, 404, "room_not_found", "Sala inexistente ou expirada.")
	case errors.Is(err, rooms.ErrCredential):
		writeError(w, 401, "invalid_participation", "Participação inválida ou expirada. Entre novamente com o código.")
	case errors.Is(err, rooms.ErrName):
		writeError(w, 400, "invalid_name", "Use um nome com 1 a 100 caracteres Unicode.")
	case errors.Is(err, rooms.ErrLimit):
		writeError(w, 429, "room_limit_exceeded", "A cota de salas, participantes ou conexões foi atingida.")
	case errors.Is(err, rooms.ErrUnavailable):
		writeError(w, 503, "rooms_unavailable", "As salas estão indisponíveis.")
	default:
		writeInternalError(w)
	}
}
