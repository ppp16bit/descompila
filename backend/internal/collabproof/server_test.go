package collabproof

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestLimitsAndShutdownWithActiveConnections(t *testing.T) {
	proof := New()
	server := httptest.NewServer(proof)
	defer server.Close()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = proof.Shutdown(ctx)
	})
	var peers []*websocket.Conn
	defer func() {
		for _, p := range peers {
			_ = p.Close()
		}
	}()
	dial := func(room string) (*websocket.Conn, *http.Response, error) {
		return websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/collab-proof/ws/"+room, nil)
	}
	for i := 0; i < 8; i++ {
		p, _, err := dial("same")
		if err != nil {
			t.Fatal(err)
		}
		peers = append(peers, p)
	}
	p, response, err := dial("same")
	if p != nil {
		p.Close()
	}
	if err == nil || response.StatusCode != 503 {
		t.Fatalf("peer limit response=%v err=%v", response, err)
	}
	response.Body.Close()
	// Existing room plus seven more fills the room cap.
	for _, room := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		p, _, err := dial(room)
		if err != nil {
			t.Fatal(err)
		}
		peers = append(peers, p)
	}
	p, response, err = dial("overflow")
	if p != nil {
		p.Close()
	}
	if err == nil || response.StatusCode != 503 {
		t.Fatalf("room limit response=%v err=%v", response, err)
	}
	response.Body.Close()
	// Exhaust global connections using a second peer in another room.
	p, _, err = dial("a")
	if err != nil {
		t.Fatal(err)
	}
	peers = append(peers, p)
	p, response, err = dial("b")
	if p != nil {
		p.Close()
	}
	if err == nil || response.StatusCode != 503 {
		t.Fatalf("connection limit response=%v err=%v", response, err)
	}
	response.Body.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := proof.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	for _, p := range peers {
		_ = p.SetReadDeadline(time.Now().Add(time.Second))
		for {
			if _, _, err := p.ReadMessage(); err != nil {
				break
			}
		}
	}
}

func TestOversizedMessageDisconnectsPeer(t *testing.T) {
	proof := New()
	server := httptest.NewServer(proof)
	defer server.Close()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = proof.Shutdown(ctx)
	}()
	p, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/collab-proof/ws/size", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	// Read loop processes sync messages until the explicit oversized-frame close.
	if err := p.WriteMessage(websocket.BinaryMessage, make([]byte, MaxMessageBytes+1)); err != nil {
		t.Fatal(err)
	}
	_ = p.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, _, err := p.ReadMessage()
		if err != nil {
			if !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
				t.Fatalf("expected size close, got %v", err)
			}
			break
		}
	}
}
