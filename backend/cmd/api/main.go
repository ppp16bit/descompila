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

	"github.com/ppp16bit/tcc-project/backend/internal/attempts"
	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
	"github.com/ppp16bit/tcc-project/backend/internal/database"
	"github.com/ppp16bit/tcc-project/backend/internal/execution"
	"github.com/ppp16bit/tcc-project/backend/internal/httpapi"
	"github.com/ppp16bit/tcc-project/backend/internal/identity"
	"github.com/ppp16bit/tcc-project/backend/internal/layouts"
	"github.com/ppp16bit/tcc-project/backend/internal/programs"
	"github.com/ppp16bit/tcc-project/backend/internal/progress"
	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
)

func main() {
	address := flag.String("addr", "127.0.0.1:8080", "endereço local da API")
	databasePath := flag.String("db", "data/caminho.db", "caminho do banco SQLite")
	secureCookies := flag.Bool("secure-cookies", false, "exigir HTTPS nos cookies de sessão (para proxy HTTPS)")
	flag.Parse()

	startupContext, startupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	db, err := database.OpenSQLite(startupContext, *databasePath)
	if err != nil {
		startupCancel()
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("Failed to close database: %v", err)
		}
	}()

	base, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	programStore := programs.NewSQLite(db)
	challengeStore := challenges.NewSQLite(db)
	if err := challengeStore.SeedDefaultCatalog(startupContext); err != nil {
		startupCancel()
		_ = db.Close()
		log.Fatalf("Failed to seed challenge catalog: %v", err)
	}
	attemptStore := attempts.NewSQLite(db)
	if recovered, err := attemptStore.InterruptRunning(startupContext, "server_restarted"); err != nil {
		startupCancel()
		_ = db.Close()
		log.Fatalf("Failed to recover interrupted attempts: %v", err)
	} else if recovered > 0 {
		log.Printf("Recovered interrupted attempts: %d", recovered)
	}
	startupCancel()
	executionBudget := execution.NewBudget(execution.MaxConcurrentRuns)
	roomManager := rooms.NewManagerWithExecutionBudget(executionBudget)
	defer func() {
		if err := roomManager.Shutdown(context.Background()); err != nil {
			log.Printf("Failed to shut down rooms: %v", err)
		}
	}()
	identityStore := identity.NewSQLite(db)
	identityService := identity.NewService(identityStore)
	identityOptions := httpapi.IdentityOptions{SecureCookies: *secureCookies, OnSessionEnd: roomManager.LeaveSession}
	mux := http.NewServeMux()
	mux.Handle("/", httpapi.NewHandlerWithIdentity(programStore, challengeStore, attemptStore, identityService, identityOptions, executionBudget))
	httpapi.RegisterRoomsWithIdentity(mux, roomManager, identityService, identityOptions)
	httpapi.RegisterIdentity(mux, identityService, identityOptions)
	httpapi.RegisterProfile(mux, identityStore, identityService, identityOptions)
	httpapi.RegisterProgress(mux, progress.NewSQLite(db), identityService, identityOptions)
	httpapi.RegisterLayouts(mux, layouts.NewSQLite(db), identityService, identityOptions)
	handlers := &handlerGroup{next: mux, beforeShutdown: roomManager.Stop}
	server := &http.Server{
		Addr:              *address,
		Handler:           handlers,
		BaseContext:       func(net.Listener) context.Context { return base },
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverErrors := make(chan error, 1)
	listener, err := net.Listen("tcp", *address)
	if err != nil {
		log.Fatalf("Failed to listen for HTTP requests: %v", err)
	}
	go func() {
		log.Printf("Caminho API listening on http://%s (database: %s)", listener.Addr(), *databasePath)
		serverErrors <- server.Serve(listener)
	}()

	signalContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP server failed: %v", err)
			_ = shutdown(context.Background(), server, handlers, cancelBase)
			return
		}
	case <-signalContext.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdown(shutdownContext, server, handlers, cancelBase); err != nil {
			log.Printf("Failed to shut down HTTP server: %v", err)
		}
	}
}
