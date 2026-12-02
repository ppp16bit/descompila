package httpapi

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/ppp16bit/descompila/backend/internal/rooms"
)

func TestRoomAttachmentsFollowMembership(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "attachments.db"))
	_, owner := h.account(t, "Ana", identity.RoleTeacher)
	guest := h.server.Client()
	newRoom := func() roomIdentityDTO {
		t.Helper()
		return decodeAuthorship[roomIdentityDTO](t, h.call(t, owner, "POST", "/api/rooms", "", nil, http.StatusCreated))
	}
	room := newRoom()
	otherRoom := newRoom()
	a := joinChatRoom(t, h, owner, room.AccessCode, "Ana")
	b := joinChatRoom(t, h, guest, room.AccessCode, "Bia")
	outside := joinChatRoom(t, h, guest, otherRoom.AccessCode, "Cris")
	roomPath := "/api/rooms/" + room.RoomID
	filePath := roomPath + "/attachments/" + strings.Repeat("a", 32)
	linkPath := roomPath + "/attachments/" + strings.Repeat("b", 32)

	pdf := []byte("%PDF-1.4\nmaterial da aula")
	upload := func(path, mediaType, token string, data []byte, want int) {
		t.Helper()
		r, err := http.NewRequest(http.MethodPut, h.server.URL+path, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", mediaType)
		r.Header.Set("X-Attachment-Name", url.PathEscape("Introdução.pdf"))
		response, err := guest.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != want {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("PUT %s: status=%d, want=%d, body=%s", path, response.StatusCode, want, body)
		}
	}
	upload(filePath, "application/pdf", b.ResumeToken, []byte("dados inválidos"), http.StatusBadRequest)
	upload(filePath, "application/pdf", b.ResumeToken, make([]byte, rooms.MaxAttachmentBytes+1), http.StatusRequestEntityTooLarge)
	upload(filePath, "application/pdf", b.ResumeToken, pdf, http.StatusNoContent)
	upload(filePath, "application/pdf", b.ResumeToken, pdf, http.StatusNoContent)

	h.call(t, owner, "PUT", linkPath, a.ResumeToken, map[string]string{"url": "javascript:alert(1)"}, http.StatusBadRequest)
	h.call(t, owner, "PUT", linkPath, a.ResumeToken, map[string]string{"url": "https://example.org/aula#parte1"}, http.StatusNoContent)
	h.call(t, guest, "GET", filePath, outside.ResumeToken, nil, http.StatusUnauthorized)
	h.call(t, guest, "GET", filePath, a.ResumeToken, nil, http.StatusUnauthorized)
	h.call(t, guest, "DELETE", linkPath, b.ResumeToken, nil, http.StatusForbidden)

	r, err := http.NewRequest(http.MethodGet, h.server.URL+filePath, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+a.ResumeToken)
	response, err := owner.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	disposition, params, headerErr := mime.ParseMediaType(response.Header.Get("Content-Disposition"))
	if readErr != nil || headerErr != nil || response.StatusCode != http.StatusOK || !bytes.Equal(data, pdf) ||
		disposition != "attachment" || params["filename"] != "Introdução.pdf" ||
		response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("Content-Type") != "application/pdf" {
		t.Fatalf("download status=%d headers=%v bytes=%d errors=(%v, %v)", response.StatusCode, response.Header, len(data), readErr, headerErr)
	}

	type attachmentState struct {
		Attachments []rooms.Attachment       `json:"attachments"`
		Capacity    rooms.AttachmentCapacity `json:"attachmentCapacity"`
	}
	readAttachments := func(client *http.Client, membership membershipDTO) attachmentState {
		t.Helper()
		return decodeAuthorship[attachmentState](t, h.call(t, client, "GET", roomPath, membership.ResumeToken, nil, http.StatusOK))
	}
	snapshot := readAttachments(guest, b)
	if snapshot.Capacity.RemainingAttachments != rooms.MaxRoomAttachments-2 ||
		snapshot.Capacity.MaxFileBytes != rooms.MaxAttachmentBytes ||
		snapshot.Capacity.RemainingBytes != (160<<20)-len(pdf) {
		t.Fatalf("remaining attachment capacity: %+v", snapshot.Capacity)
	}
	if shared := snapshot.Attachments; len(shared) != 2 || shared[0].Name != "Introdução.pdf" || !shared[0].CanRemove ||
		shared[1].CanRemove || shared[1].URL != "https://example.org/aula#parte1" {
		t.Fatalf("shared attachments: %+v", shared)
	}
	h.call(t, guest, "POST", roomPath+"/leave", b.ResumeToken, nil, http.StatusNoContent)
	h.call(t, guest, "GET", filePath, b.ResumeToken, nil, http.StatusUnauthorized)
	if shared := readAttachments(owner, a).Attachments; len(shared) != 2 || !shared[0].CanRemove {
		t.Fatalf("the creator should still see uploads after the sender leaves: %+v", shared)
	}
	h.call(t, owner, "DELETE", filePath, a.ResumeToken, nil, http.StatusNoContent)
	h.call(t, owner, "GET", filePath, a.ResumeToken, nil, http.StatusNotFound)
	if remaining := readAttachments(owner, a).Capacity; remaining.RemainingAttachments != rooms.MaxRoomAttachments-1 ||
		remaining.RemainingBytes != 160<<20 {
		t.Fatalf("removing a file must restore capacity: %+v", remaining)
	}
	h.call(t, owner, "POST", roomPath+"/leave", a.ResumeToken, nil, http.StatusNoContent)
	h.call(t, guest, "POST", "/api/rooms/join", "", map[string]string{"name": "Outra pessoa", "accessCode": room.AccessCode}, http.StatusNotFound)
}

func TestVoicePhotoIsPrivateToCurrentCall(t *testing.T) {
	manager := rooms.NewManager()
	t.Cleanup(manager.Stop)
	room, err := manager.Create()
	if err != nil {
		t.Fatal(err)
	}
	join := func(name string) rooms.Membership {
		t.Helper()
		member, err := manager.Join(room.AccessCode, name)
		if err != nil {
			t.Fatal(err)
		}
		return member
	}
	a, b, listener := join("Ana"), join("Bia"), join("Cris")
	peerA, err := manager.JoinVoice(room.RoomID, a.ResumeToken, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { manager.ReleaseVoice(peerA) })
	peerB, err := manager.JoinVoice(room.RoomID, b.ResumeToken, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { manager.ReleaseVoice(peerB) })

	mux := http.NewServeMux()
	RegisterRoomVoice(mux, manager, nil, IdentityOptions{}, VoiceICE{})
	path := "/api/rooms/" + room.RoomID + "/voice/" + peerA.ID() + "/photo"
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 160, 192))); err != nil {
		t.Fatal(err)
	}
	call := func(method, query, token string, body []byte, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path+query, bytes.NewReader(body))
		r.Header.Set("Content-Type", "image/png")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s status=%d, want=%d, body=%s", method, query, w.Code, want, w.Body)
		}
		return w
	}
	call("PUT", "?revision=1", b.ResumeToken, photo.Bytes(), http.StatusForbidden)
	call("PUT", "?revision=1", a.ResumeToken, []byte("invalid photo"), http.StatusBadRequest)
	call("PUT", "?revision=1", a.ResumeToken, photo.Bytes(), http.StatusNoContent)
	call("GET", "", listener.ResumeToken, nil, http.StatusForbidden)
	call("GET", "", "", nil, http.StatusUnauthorized)
	response := call("GET", "", b.ResumeToken, nil, http.StatusOK)
	if !bytes.Equal(response.Body.Bytes(), photo.Bytes()) || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("a call participant must receive the photo in a private response")
	}

	call("DELETE", "?revision=3", a.ResumeToken, nil, http.StatusNoContent)
	call("PUT", "?revision=2", a.ResumeToken, photo.Bytes(), http.StatusNoContent)
	call("GET", "", b.ResumeToken, nil, http.StatusNotFound)
	call("PUT", "?revision=4", a.ResumeToken, photo.Bytes(), http.StatusNoContent)
	if err := manager.Leave(room.RoomID, a.ResumeToken); err != nil {
		t.Fatal(err)
	}
	call("GET", "", b.ResumeToken, nil, http.StatusNotFound)
}
