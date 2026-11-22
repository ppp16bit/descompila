package httpapi

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ppp16bit/tcc-project/backend/internal/identity"
)

func TestAccountProfilePersistsPrivately(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.db")
	api := newAuthorshipAPI(t, path)
	owner, client := api.account(t, "Ana", identity.RoleTeacher)
	other, otherClient := api.account(t, "Bia", identity.RoleStudent)
	const endpoint = "/api/me/profile"
	const photoEndpoint = endpoint + "/photo"

	initial := decodeAuthorship[profileResponse](t, api.call(t, client, "GET", endpoint, "", nil, 200))
	if initial.UserID != owner.ID || initial.Name != owner.Name || initial.Description != "" || initial.PhotoVersion != "" {
		t.Fatalf("default profile: %+v", initial)
	}
	api.call(t, api.server.Client(), "GET", endpoint, "", nil, 401)
	api.call(t, api.server.Client(), "GET", photoEndpoint, "", nil, 401)
	api.call(t, client, "PUT", endpoint, "", map[string]string{"name": "Nova Ana", "description": strings.Repeat("á", 281)}, 400)
	content := map[string]string{"name": "  Nova Ana  ", "description": "Aprendendo Caminho.\nOlá! ♡"}
	api.call(t, otherClient, "PUT", endpoint, "", content, 409, map[string]string{"X-Profile-Account": owner.ID})
	api.call(t, client, "PUT", endpoint, "", content, 200)

	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 48, 96))); err != nil {
		t.Fatal(err)
	}
	putPhoto := func(imageData []byte, status int) []byte {
		t.Helper()
		r, err := http.NewRequest("PUT", api.server.URL+photoEndpoint, bytes.NewReader(imageData))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "image/png")
		r.Header.Set("Origin", api.server.URL)
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != status {
			t.Fatalf("upload photo status=%d body=%s err=%v", response.StatusCode, data, err)
		}
		return data
	}
	putPhoto([]byte("isto não é uma imagem"), 400)
	putPhoto(make([]byte, identity.MaxProfilePhotoBytes+1), 413)
	uploaded := decodeAuthorship[profileResponse](t, putPhoto(photo.Bytes(), 200))
	if uploaded.UserID != owner.ID || uploaded.PhotoVersion == "" {
		t.Fatalf("upload response: %+v", uploaded)
	}
	photoURL := photoEndpoint + "?v=" + uploaded.PhotoVersion
	api.call(t, otherClient, "GET", photoURL, "", nil, 404)

	content["description"] = "Descrição atualizada depois da foto."
	saved := decodeAuthorship[profileResponse](t, api.call(t, client, "PUT", endpoint, "", content, 200))
	if saved.Name != "Nova Ana" || saved.Description != content["description"] || saved.PhotoVersion != uploaded.PhotoVersion {
		t.Fatalf("updated profile: %+v", saved)
	}
	independent := decodeAuthorship[profileResponse](t, api.call(t, otherClient, "GET", endpoint, "", nil, 200))
	if independent.UserID != other.ID || independent.Name != other.Name || independent.Description != "" || independent.PhotoVersion != "" {
		t.Fatalf("other profile: %+v", independent)
	}

	api.close(t)
	reopened := newAuthorshipAPI(t, path)
	reopened.login(t, client, owner.Name)
	restored := decodeAuthorship[profileResponse](t, reopened.call(t, client, "GET", endpoint, "", nil, 200))
	if restored != saved {
		t.Fatalf("expected saved profile after reopening SQLite: got %+v, want %+v", restored, saved)
	}
	response, err := client.Get(reopened.server.URL + photoURL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != 200 || response.Header.Get("Content-Type") != "image/png" ||
		response.Header.Get("Cache-Control") != "no-store" || !bytes.Equal(data, photo.Bytes()) {
		t.Fatalf("photo not restored: status=%d headers=%v bytes=%d err=%v", response.StatusCode, response.Header, len(data), err)
	}
}
