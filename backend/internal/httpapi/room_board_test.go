package httpapi

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/identity"
	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
)

func TestRoomBoardHTTPSharedEditsAndLifecycle(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "board.db"))
	_, owner := h.account(t, "Ana", identity.RoleTeacher)
	guest := &http.Client{Timeout: 5 * time.Second}
	r := decodeAuthorship[roomIdentityDTO](t, h.call(t, owner, "POST", "/api/rooms", "", nil, 201))
	a := joinChatRoom(t, h, owner, r.AccessCode, "Ana")
	b := joinChatRoom(t, h, guest, r.AccessCode, "Bia")
	base := "/api/rooms/" + r.RoomID
	path := base + "/board"

	change := func(id, revision uint64, color string) rooms.BoardChange {
		drawing := rooms.Drawing{ID: id, Tool: "rectangle", Color: color, Points: []rooms.BoardPoint{{X: 1, Y: 2}, {X: 9, Y: 10}}}
		return rooms.BoardChange{ID: id, Revision: &revision, Drawing: &drawing}
	}
	patch := func(client *http.Client, token string, expected int, changes ...rooms.BoardChange) []byte {
		return h.call(t, client, "PATCH", path, token, rooms.BoardPatch{Changes: changes}, expected)
	}
	empty := decodeAuthorship[rooms.Board](t, h.call(t, owner, "GET", path, a.ResumeToken, nil, 200))
	if empty.Revision != 0 || empty.Shapes == nil || len(empty.Shapes) != 0 {
		t.Fatal(empty)
	}
	h.call(t, guest, "GET", path, a.ResumeToken, nil, 401)
	h.call(t, owner, "GET", path+"?revision=invalid", a.ResumeToken, nil, 400)

	patch(owner, a.ResumeToken, 200, change(1, 0, "#99aa66"))
	patch(guest, b.ResumeToken, 200, change(2, 0, "#22aa44"))
	patch(owner, a.ResumeToken, 200, change(1, 1, "#439944"))
	// A stale edit fails atomically, including the independent creation in it.
	patch(guest, b.ResumeToken, 409, change(3, 0, "#999999"), change(1, 1, "#994433"))
	invalid := change(4, 0, "#22aa44")
	invalid.Drawing.Tool = "pointer"
	patch(guest, b.ResumeToken, 400, invalid)
	got := decodeAuthorship[rooms.Board](t, h.call(t, guest, "GET", path+"?revision=2", b.ResumeToken, nil, 200))
	if got.Revision != 3 || len(got.Shapes) != 2 || got.Shapes[0].Color != "#439944" || got.Shapes[1].Revision != 2 {
		t.Fatal(got)
	}
	h.call(t, owner, "GET", path+"?revision=3", a.ResumeToken, nil, 204)

	var stale, current uint64 = 2, 3
	h.call(t, guest, "PATCH", path, b.ResumeToken, rooms.BoardPatch{ClearRevision: &stale}, 409)
	cleared := decodeAuthorship[rooms.Board](t, h.call(t, guest, "PATCH", path, b.ResumeToken, rooms.BoardPatch{ClearRevision: &current}, 200))
	if cleared.Revision != 4 || len(cleared.Shapes) != 0 {
		t.Fatal(cleared)
	}
	h.call(t, owner, "POST", base+"/leave", a.ResumeToken, nil, 204)
	h.call(t, guest, "GET", path, b.ResumeToken, nil, 200)
	h.call(t, guest, "POST", base+"/leave", b.ResumeToken, nil, 204)
	h.call(t, guest, "GET", path, b.ResumeToken, nil, 404)
}
