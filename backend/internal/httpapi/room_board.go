package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
)

func registerRoomBoard(mux *http.ServeMux, manager *rooms.Manager, accounts *identityHTTP) {
	mux.HandleFunc("/api/rooms/{id}/board", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodPatch {
			methodNotAllowed(w, "GET, PATCH")
			return
		}
		token := bearer(r)
		if _, _, ok := accounts.roomUser(w, r, manager, token); !ok {
			return
		}
		id := r.PathValue("id")
		if r.Method == http.MethodGet {
			revision, ok := boardReadRevision(r.URL.RawQuery)
			if !ok {
				writeError(w, http.StatusBadRequest, "invalid_board_revision", "Informe uma revisão válida da lousa.")
				return
			}
			board, changed, err := manager.GetBoard(id, token, revision)
			if err != nil {
				writeRoomError(w, err)
				return
			}
			if !changed {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			writeBoard(w, board)
			return
		}

		if !acceptsJSON(r) {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie application/json.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, rooms.MaxBoardBytes+(16<<10))
		var patch rooms.BoardPatch
		if err := decodeSingleJSON(r.Body, &patch); err != nil {
			writeDecodeError(w, err)
			return
		}
		board, err := manager.PatchBoard(id, token, patch)
		switch {
		case errors.Is(err, rooms.ErrBoardInvalid):
			writeError(w, http.StatusBadRequest, "invalid_board_change", "Confira os dados da alteração na lousa.")
		case errors.Is(err, rooms.ErrBoardConflict):
			writeError(w, http.StatusConflict, "board_conflict", "A lousa mudou durante a edição. Veja a versão atual e tente novamente.")
		case errors.Is(err, rooms.ErrBoardLimit):
			writeError(w, http.StatusRequestEntityTooLarge, "board_limit", "A lousa da sala atingiu seu limite. Remova desenhos para continuar.")
		case err != nil:
			writeRoomError(w, err)
		default:
			writeBoard(w, board)
		}
	})
}

func writeBoard(w http.ResponseWriter, board rooms.Board) {
	writeJSON(w, http.StatusOK, struct {
		rooms.Board
		Realtime bool `json:"realtime"`
	}{Board: board, Realtime: true})
}

func boardReadRevision(rawQuery string) (*uint64, bool) {
	if rawQuery == "" {
		return nil, true
	}
	query, err := url.ParseQuery(rawQuery)
	values := query["revision"]
	if err != nil || len(query) != 1 || len(values) != 1 {
		return nil, false
	}
	revision, err := strconv.ParseUint(values[0], 10, 64)
	return &revision, err == nil
}
