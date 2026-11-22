package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/collabproof"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8081", "local address (loopback only)")
	flag.Parse()
	host, _, err := net.SplitHostPort(*addr)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		log.Fatal("Collaboration proof server requires a loopback IP address")
	}
	proof := collabproof.New()
	srv := &http.Server{Addr: *addr, Handler: proof, ReadHeaderTimeout: 5 * time.Second}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("Failed to listen for HTTP requests: %v", err)
	}
	stopped, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failures := make(chan error, 1)
	go func() {
		log.Printf("Collaboration proof server listening on http://%s", listener.Addr())
		failures <- srv.Serve(listener)
	}()
	select {
	case <-stopped.Done():
	case err := <-failures:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP server failed: %v", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// WebSocket connections are hijacked: HTTP Shutdown cannot close them.
	if err := proof.Shutdown(ctx); err != nil {
		log.Printf("Failed to shut down collaboration rooms: %v", err)
	}
	if err := srv.Shutdown(ctx); err != nil {
		_ = srv.Close()
	}
}
