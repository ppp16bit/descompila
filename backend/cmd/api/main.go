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
		log.Fatalf("preparar banco de dados: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("fechar banco de dados: %v", err)
		}
	}()

	base, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	programStore := programs.NewSQLite(db)
	challengeStore := challenges.NewSQLite(db)
	attemptStore := attempts.NewSQLite(db)
	if recovered, err := attemptStore.InterruptRunning(startupContext, "server_restarted"); err != nil {
		startupCancel()
		_ = db.Close()
		log.Fatalf("recuperar tentativas interrompidas: %v", err)
	} else if recovered > 0 {
		log.Printf("tentativas interrompidas recuperadas: %d", recovered)
	}
	roomHistory := rooms.NewSQLite(db)
	if err := roomHistory.Recover(startupContext); err != nil {
		startupCancel()
		_ = db.Close()
		log.Fatalf("recuperar histórico das salas: %v", err)
	}
	startupCancel()
	roomManager := rooms.NewManagerWithHistory(roomHistory)
	defer func() {
		if err := roomManager.Shutdown(context.Background()); err != nil {
			log.Printf("encerrar salas: %v", err)
		}
	}()
	identityService := identity.NewService(identity.NewSQLite(db))
	identityOptions := httpapi.IdentityOptions{SecureCookies: *secureCookies}
	mux := http.NewServeMux()
	mux.Handle("/", httpapi.NewHandlerWithIdentity(programStore, challengeStore, attemptStore, identityService, identityOptions))
	httpapi.RegisterRoomsWithIdentity(mux, roomManager, identityService, identityOptions)
	httpapi.RegisterIdentity(mux, identityService, identityOptions)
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
		log.Printf("abrir servidor HTTP: %v", err)
		return
	}
	go func() {
		log.Printf("Caminho API em http://%s (banco: %s)", listener.Addr(), *databasePath)
		serverErrors <- server.Serve(listener)
	}()

	signalContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("servidor HTTP: %v", err)
			_ = shutdown(context.Background(), server, handlers, cancelBase)
			return
		}
	case <-signalContext.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdown(shutdownContext, server, handlers, cancelBase); err != nil {
			log.Printf("encerrar servidor HTTP: %v", err)
		}
	}
}
