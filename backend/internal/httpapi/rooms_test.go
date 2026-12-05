package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/ppp16bit/descompila/backend/internal/httpapi"
	"github.com/ppp16bit/descompila/backend/internal/rooms"
)

func TestRoomsHTTPAuthorizationAndLifecycle(t *testing.T) {
	manager := rooms.NewManager()
	mux := http.NewServeMux()
	httpapi.RegisterRooms(mux, manager)
	server := httptest.NewServer(mux)
	defer server.Close()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := manager.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	}()
	created := serve(t, mux, "POST", "/api/rooms", "")
	if created.Code != 201 {
		t.Fatal(created.Body.String())
	}
	var identity struct {
		RoomID     string `json:"roomId"`
		AccessCode string `json:"accessCode"`
		InstanceID string `json:"instanceId"`
	}
	_ = json.Unmarshal(created.Body.Bytes(), &identity)
	body, _ := json.Marshal(map[string]string{"accessCode": identity.AccessCode, "name": "  Ana  "})
	joined := serve(t, mux, "POST", "/api/rooms/join", string(body))
	if joined.Code != 200 {
		t.Fatal(joined.Body.String())
	}
	var membership struct {
		ParticipantID string `json:"participantId"`
		ResumeToken   string `json:"resumeToken"`
		Name          string `json:"name"`
	}
	_ = json.Unmarshal(joined.Body.Bytes(), &membership)
	if membership.Name != "Ana" || identity.InstanceID == "" {
		t.Fatal("invalid membership")
	}
	uri := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/rooms-sync/" + identity.RoomID
	invalid := websocket.Dialer{Subprotocols: []string{"caminho-room-v1", "resume.invalid", "client.123"}}
	if conn, response, err := invalid.Dial(uri, nil); err == nil {
		conn.Close()
		t.Fatal("invalid credential upgraded")
	} else if response.StatusCode != 401 {
		t.Fatalf("status=%d", response.StatusCode)
	} else {
		response.Body.Close()
	}
	// Unknown room must not be auto-created by a websocket or inspection request.
	if conn, response, err := invalid.Dial(strings.Replace(uri, identity.RoomID, "unknown", 1), nil); err == nil {
		conn.Close()
		t.Fatal("unknown upgraded")
	} else if response.StatusCode != 404 {
		t.Fatalf("status=%d", response.StatusCode)
	} else {
		response.Body.Close()
	}
	dialer := websocket.Dialer{Subprotocols: []string{"caminho-room-v1", "resume." + membership.ResumeToken, "client.123"}}
	conn, _, err := dialer.Dial(uri, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if conn.Subprotocol() != "caminho-room-v1" {
		t.Fatal("credential echoed as subprotocol")
	}
	workspacePath := "/api/rooms/" + identity.RoomID + "/workspace"
	if created.Header().Get("Location") != workspacePath {
		t.Fatal(created.Header())
	}
	if legacy := serve(t, mux, "GET", "/api/rooms/"+identity.RoomID, ""); legacy.Code != http.StatusNotFound {
		t.Fatal(legacy.Code, legacy.Body.String())
	}
	request := httptest.NewRequest("GET", workspacePath, nil)
	request.Header.Set("Authorization", "Bearer "+membership.ResumeToken)
	result := httptest.NewRecorder()
	mux.ServeHTTP(result, request)
	if result.Code != 200 || strings.Contains(result.Body.String(), membership.ResumeToken) || !strings.Contains(result.Body.String(), `"connected":true`) {
		t.Fatalf("status=%d body=%s", result.Code, result.Body.String())
	}
	// Reconnection replaces the old socket. Closing it late leaves the replacement.
	next, _, err := dialer.Dial(uri, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	conn.Close()
	result = httptest.NewRecorder()
	mux.ServeHTTP(result, request)
	if !strings.Contains(result.Body.String(), `"connected":true`) {
		t.Fatal(result.Body.String())
	}
	leave := httptest.NewRequest("POST", "/api/rooms/"+identity.RoomID+"/leave", nil)
	leave.Header.Set("Authorization", "Bearer "+membership.ResumeToken)
	result = httptest.NewRecorder()
	mux.ServeHTTP(result, leave)
	if result.Code != 204 {
		t.Fatal(result.Body.String())
	}
	result = httptest.NewRecorder()
	mux.ServeHTTP(result, request)
	if result.Code != 404 {
		t.Fatalf("room should be removed after its last member leaves: %d", result.Code)
	}
}

func TestRoomJoinValidation(t *testing.T) {
	manager := rooms.NewManager()
	defer manager.Shutdown(context.Background())
	mux := http.NewServeMux()
	httpapi.RegisterRooms(mux, manager)
	for _, body := range []string{`null`, `{}`, `{"accessCode":null,"name":"Ana"}`, `{"accessCode":"x","name":7}`, `{"accessCode":"x","name":"Ana","resumeToken":"x"}`, `{"accessCode":"x","name":"Ana"}{}`, string([]byte{'{', '"', 'x', '"', ':', '"', 0xff, '"', '}'})} {
		response := serve(t, mux, "POST", "/api/rooms/join", body)
		if response.Code != 400 {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	}
	if response := serve(t, mux, "POST", "/api/rooms/join", `{"accessCode":"x","name":"Ana"}`); response.Code != 404 {
		t.Fatal(response.Body.String())
	}
}
