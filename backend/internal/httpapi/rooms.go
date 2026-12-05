package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/gorilla/websocket"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/ppp16bit/descompila/backend/internal/rooms"
)

type roomIdentityDTO struct {
	RoomID     string `json:"roomId"`
	AccessCode string `json:"accessCode"`
	InstanceID string `json:"instanceId"`
}
type membershipDTO struct {
	RoomID        string  `json:"roomId"`
	InstanceID    string  `json:"instanceId"`
	ParticipantID string  `json:"participantId"`
	ResumeToken   string  `json:"resumeToken"`
	Name          string  `json:"name"`
	Color         string  `json:"color"`
	UserID        *string `json:"userId"`
}
type participantDTO struct {
	ParticipantID string  `json:"participantId"`
	Name          string  `json:"name"`
	Color         string  `json:"color"`
	Connected     bool    `json:"connected"`
	InVoice       bool    `json:"inVoice"`
	ConnectionID  string  `json:"connectionId,omitempty"`
	UserID        *string `json:"userId"`
	IsCreator     bool    `json:"isCreator"`
}

type roomStateDTO struct {
	roomIdentityDTO
	roomMetadataDTO
	Participants       []participantDTO         `json:"participants"`
	Attachments        []rooms.Attachment       `json:"attachments"`
	AttachmentCapacity rooms.AttachmentCapacity `json:"attachmentCapacity"`
}

type roomWorkspaceDTO struct {
	Room      roomStateDTO            `json:"room"`
	Inputs    roomInputsDTO           `json:"inputs"`
	Execution *roomExecutionStatusDTO `json:"execution"`
}

func roomState(state rooms.RoomState) roomStateDTO {
	participants := make([]participantDTO, 0, len(state.Participants))
	for _, p := range state.Participants {
		participants = append(participants, participantDTO{
			ParticipantID: p.ID, Name: p.Name, Color: p.Color,
			Connected: p.Connected, InVoice: p.InVoice, ConnectionID: p.ConnectionID,
			UserID: optionalUserID(p.UserID), IsCreator: p.IsCreator,
		})
	}
	sort.Slice(participants, func(i, j int) bool { return participants[i].ParticipantID < participants[j].ParticipantID })
	return roomStateDTO{
		roomIdentityDTO: roomIdentityDTO{state.RoomID, state.AccessCode, state.InstanceID},
		roomMetadataDTO: roomMetadata(state.Record),
		Participants:    participants, Attachments: state.Attachments, AttachmentCapacity: state.AttachmentCapacity,
	}
}

func roomMembership(value rooms.Membership) membershipDTO {
	return membershipDTO{value.RoomID, value.InstanceID, value.ParticipantID, value.ResumeToken, value.Name, value.Color, optionalUserID(value.UserID)}
}

func RegisterRooms(mux *http.ServeMux, manager *rooms.Manager) {
	registerRooms(mux, manager, nil, NewLocalRunner())
}

func RegisterRoomsWithIdentity(mux *http.ServeMux, manager *rooms.Manager, accounts *identity.Service, options IdentityOptions) {
	RegisterRoomsWithRunner(mux, manager, accounts, options, NewLocalRunner())
}

func RegisterRoomsWithRunner(mux *http.ServeMux, manager *rooms.Manager, accounts *identity.Service, options IdentityOptions, runner execution.Runner) {
	registerRooms(mux, manager, &identityHTTP{service: accounts, options: options}, runner)
}

func registerRooms(mux *http.ServeMux, manager *rooms.Manager, accounts *identityHTTP, runner execution.Runner) {
	registerRoomExecution(mux, manager, runner, accounts)
	registerRoomManagement(mux, manager, accounts)
	registerRoomMessages(mux, manager, accounts)
	registerRoomBoard(mux, manager, accounts)
	registerRoomAttachments(mux, manager, accounts)
	mux.HandleFunc("/api/rooms", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		user, ok := accounts.resourceCreator(w, r)
		if !ok {
			return
		}
		var options rooms.CreateOptions
		var name *string
		if r.ContentLength != 0 {
			var request *struct {
				Title *string `json:"title"`
				Name  *string `json:"name"`
			}
			if !readRoomJSON(w, r, &request) {
				return
			}
			if request == nil {
				writeError(w, 400, "invalid_request", "Envie um objeto com name e title opcionais.")
				return
			}
			if user == nil && (request.Title != nil || request.Name == nil) {
				writeIdentityError(w, identity.ErrSession)
				return
			}
			if request.Title != nil {
				options.Title = *request.Title
			}
			name = request.Name
		}
		ownerID := ""
		if user != nil {
			ownerID = user.ID
		}
		if name != nil {
			displayName := *name
			joinSession := ""
			var checkSession func() error
			if user != nil {
				displayName = user.Name
				joinSession, _ = sessionCookie(r)
				checkSession = accounts.sessionCheck(r, user.ID)
			}
			room, membership, err := manager.CreateJoinedRoom(r.Context(), ownerID, options, displayName, joinSession, checkSession)
			if errors.Is(err, identity.ErrSession) || errors.Is(err, identity.ErrBusy) {
				writeIdentityError(w, err)
				return
			}
			if err != nil {
				writeRoomError(w, err)
				return
			}
			w.Header().Set("Location", "/api/rooms/"+room.RoomID+"/workspace")
			writeJSON(w, 201, struct {
				membershipDTO
				AccessCode string `json:"accessCode"`
			}{roomMembership(membership), room.AccessCode})
			return
		}
		room, err := manager.CreateRoom(r.Context(), ownerID, options)
		if err != nil {
			writeRoomError(w, err)
			return
		}
		w.Header().Set("Location", "/api/rooms/"+room.RoomID+"/workspace")
		writeJSON(w, 201, roomIdentityDTO{room.RoomID, room.AccessCode, room.InstanceID})
	})
	mux.HandleFunc("/api/rooms/join", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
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
		user, ok := accounts.optionalUser(w, r)
		if !ok {
			return
		}
		if user != nil {
			request.Name = &user.Name
		}
		if request.AccessCode == nil || request.Name == nil {
			writeError(w, 400, "invalid_request", "Informe accessCode e name como texto.")
			return
		}
		var membership rooms.Membership
		var err error
		if user == nil {
			membership, err = manager.Join(*request.AccessCode, *request.Name)
		} else {
			session, _ := sessionCookie(r)
			membership, err = manager.JoinAccount(*request.AccessCode, user.ID, user.Name, session, accounts.sessionCheck(r, user.ID))
			if errors.Is(err, identity.ErrSession) || errors.Is(err, identity.ErrBusy) {
				writeIdentityError(w, err)
				return
			}
		}
		if err != nil {
			writeRoomError(w, err)
			return
		}
		writeJSON(w, 200, roomMembership(membership))
	})
	mux.HandleFunc("/api/rooms/{id}/workspace", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			methodNotAllowed(w, "GET")
			return
		}
		user, ok := accounts.optionalUser(w, r)
		if !ok {
			return
		}
		userID := ""
		if user != nil {
			userID = user.ID
		}
		snapshot, err := manager.GetWorkspace(r.PathValue("id"), bearer(r), userID)
		if err != nil {
			writeRoomError(w, err)
			return
		}
		writeJSON(w, 200, roomWorkspaceDTO{
			Room:      roomState(snapshot.Room),
			Inputs:    roomInputsDTO{snapshot.Inputs.Revision, snapshot.Inputs.Values},
			Execution: currentRoomExecutionStatus(snapshot.Execution),
		})
	})
	mux.HandleFunc("/api/rooms/{id}/leave", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		if _, _, ok := accounts.roomUser(w, r, manager, bearer(r)); !ok {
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
		if accounts != nil && accounts.options.PublicDeployment && !accounts.sameOrigin(r) {
			writeError(w, http.StatusForbidden, "cross_origin_request", "Use a mesma origem da plataforma para entrar na sala.")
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
		user, bound, ok := accounts.roomUser(w, r, manager, token)
		if !ok {
			return
		}
		// Admission precedes Upgrade and every byte of CRDT processing.
		connection, err := manager.Connect(r.PathValue("id"), token, clientID)
		if err != nil {
			writeRoomError(w, err)
			return
		}
		defer manager.Release(connection)
		var checkSession func() error
		if bound {
			checkSession = accounts.sessionCheck(r, user.ID)
		}
		serveCollaborationSocket(w, r, connection.Document, connection.Peer, func() error {
			if checkSession != nil {
				if err := checkSession(); err != nil {
					return err
				}
			}
			return manager.CheckLiveAccess(connection.RoomID, token)
		})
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
	var limit *execution.InputLimitError
	switch {
	case errors.As(err, &limit):
		writeError(w, 413, limit.Code, limit.Message)
	case errors.Is(err, rooms.ErrClosed):
		writeError(w, 410, "room_closed", "Esta sala foi encerrada.")
	case errors.Is(err, rooms.ErrTitle):
		writeError(w, 400, "invalid_room_title", "Use um título com até 100 caracteres, sem caracteres de controle.")
	case errors.Is(err, rooms.ErrInputsConflict):
		writeError(w, 409, "inputs_revision_conflict", "As entradas foram alteradas. Recarregue a versão compartilhada antes de salvar ou executar.")
	case errors.Is(err, rooms.ErrSourceConflict):
		writeError(w, 409, "source_conflict", "O código local difere do estado aceito no Go. Aguarde a sincronização e tente novamente.")
	case errors.Is(err, rooms.ErrExecutionActive):
		writeError(w, 409, "execution_active", "Já existe uma execução ativa ou cancelando nesta sala.")
	case errors.Is(err, rooms.ErrExecutionChanged):
		writeError(w, 409, "room_execution_changed", "Esta execução não está mais aguardando uma entrada. Confira a execução atual da sala.")
	case errors.Is(err, execution.ErrBusy):
		writeExecutionBusy(w)
	case errors.Is(err, rooms.ErrExecutionNotFound):
		writeError(w, 404, "room_execution_not_found", "Execução não encontrada nesta sala, ou indisponível para esta operação.")
	case errors.Is(err, rooms.ErrSourceLimit):
		writeError(w, 413, "source_too_large", "O código excede o limite de 65536 bytes.")
	case errors.Is(err, rooms.ErrInvalidInputs):
		writeError(w, 400, "invalid_inputs", "As entradas devem conter texto UTF-8 válido.")
	case errors.Is(err, rooms.ErrNotFound):
		writeError(w, 404, "room_not_found", "Sala inexistente ou expirada.")
	case errors.Is(err, rooms.ErrCredential):
		writeError(w, 401, "invalid_participation", "Participação inválida ou expirada. Entre novamente com o código.")
	case errors.Is(err, rooms.ErrAccount):
		writeError(w, 401, "participation_account_mismatch", "Entre com a conta vinculada a esta participação ou entre novamente na sala.")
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
