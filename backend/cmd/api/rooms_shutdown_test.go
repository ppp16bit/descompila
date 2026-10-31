package main

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/ppp16bit/tcc-project/backend/internal/httpapi"
	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
)

func TestShutdownClosesManagedWebSocketBeforeHandlerWait(t *testing.T) {
	manager := rooms.NewManager()
	defer manager.Shutdown(context.Background())
	room, err := manager.Create()
	if err != nil {
		t.Fatal(err)
	}
	member, err := manager.Join(room.AccessCode, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	httpapi.RegisterRooms(mux, manager)
	group := &handlerGroup{next: mux, beforeShutdown: manager.Stop}
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: group, BaseContext: func(net.Listener) context.Context { return base }}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	defer server.Close()
	dialer := websocket.Dialer{Subprotocols: []string{"caminho-room-v1", "resume." + member.ResumeToken, "client.12"}}
	peer, _, err := dialer.Dial("ws://"+listener.Addr().String()+"/api/rooms-sync/"+room.RoomID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	finished := make(chan error, 1)
	go func() { finished <- shutdown(ctx, server, group, cancel) }()
	if err := await(t, finished); err != nil {
		t.Fatal(err)
	}
	if err := manager.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	for {
		if _, _, err := peer.ReadMessage(); err != nil {
			break
		}
	}
	if base.Err() == nil {
		t.Fatal("base context not cancelled")
	}
	if _, err := manager.Create(); err == nil {
		t.Fatal("admission still open")
	}
	_ = await(t, served)
}
