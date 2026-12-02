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

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/database"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/httpapi"
	"github.com/ppp16bit/descompila/backend/internal/identity"
	"github.com/ppp16bit/descompila/backend/internal/layouts"
	"github.com/ppp16bit/descompila/backend/internal/programs"
	"github.com/ppp16bit/descompila/backend/internal/progress"
	"github.com/ppp16bit/descompila/backend/internal/rooms"
)

func main() {
	address := flag.String("addr", "127.0.0.1:8080", "endereço local da API")
	databasePath := flag.String("db", "data/caminho.db", "caminho do banco SQLite")
	secureCookies := flag.Bool("secure-cookies", false, "exigir HTTPS nos cookies de sessão (para proxy HTTPS)")
	maxConcurrentRuns := flag.Int("max-concurrent-runs", execution.MaxConcurrentRuns, "limite de execuções simultâneas")
	publicDeployment := flag.Bool("public-deployment", false, "aplicar a política do deploy público atrás do Caddy")
	workerSocket := flag.String("worker-socket", "", "socket Unix do serviço de execução")
	serveWorkerSocket := flag.String("serve-worker", "", "iniciar o serviço de execução neste socket Unix")
	checkWorkerSocket := flag.String("check-worker", "", "verificar se o serviço de execução responde neste socket Unix")
	runJob := flag.Bool("run-job", false, "executar somente o trabalho recebido pela entrada padrão")
	checkJob := flag.Bool("check-job", false, "analisar somente o código recebido pela entrada padrão")
	flag.Parse()
	if *checkJob {
		if err := execution.RunCheckJob(os.Stdin, os.Stdout, httpapi.NewLocalRunner()); err != nil {
			os.Exit(1)
		}
		return
	}
	if *runJob {
		if err := execution.RunJob(os.Stdin, os.Stdout, httpapi.NewLocalRunner()); err != nil {
			os.Exit(1)
		}
		return
	}
	if *checkWorkerSocket != "" {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if !execution.NewRemoteRunner(*checkWorkerSocket).Healthy(ctx) {
			os.Exit(1)
		}
		return
	}
	if *maxConcurrentRuns < 1 || *maxConcurrentRuns > execution.MaxConcurrentRuns {
		log.Fatalf("Invalid -max-concurrent-runs value %d: expected 1 to %d", *maxConcurrentRuns, execution.MaxConcurrentRuns)
	}
	if *serveWorkerSocket != "" {
		serveWorker(*serveWorkerSocket, execution.NewBudget(*maxConcurrentRuns))
		return
	}
	if *publicDeployment && (!*secureCookies || *workerSocket == "") {
		log.Fatal("Public deployment requires -secure-cookies and -worker-socket")
	}

	voiceICE, err := httpapi.LoadVoiceICE(os.Getenv("CAMINHO_VOICE_TURN_URLS"), os.Getenv("CAMINHO_VOICE_TURN_SECRET_FILE"))
	if err != nil {
		log.Fatalf("Invalid room voice configuration: %v", err)
	}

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
	if err := challengeStore.SyncFixedCatalog(startupContext); err != nil {
		startupCancel()
		_ = db.Close()
		log.Fatalf("Failed to sync challenge catalog: %v", err)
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
	executionBudget := execution.NewBudget(*maxConcurrentRuns)
	roomManager := rooms.NewManagerWithExecutionBudget(executionBudget)
	defer func() {
		if err := roomManager.Shutdown(context.Background()); err != nil {
			log.Printf("Failed to shut down rooms: %v", err)
		}
	}()
	identityStore := identity.NewSQLite(db)
	identityService := identity.NewService(identityStore)
	identityOptions := httpapi.IdentityOptions{
		SecureCookies: *secureCookies, PublicDeployment: *publicDeployment, OnSessionEnd: roomManager.LeaveSession,
	}
	var runner execution.Runner = httpapi.NewLocalRunner()
	var remote *execution.RemoteRunner
	if *workerSocket != "" {
		remote = execution.NewRemoteRunner(*workerSocket)
		runner = remote
	}
	mux := http.NewServeMux()
	mux.Handle("/", httpapi.NewHandlerWithRunner(programStore, challengeStore, attemptStore, identityService, identityOptions, executionBudget, runner))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if db.SQL().PingContext(ctx) != nil || (remote != nil && !remote.Healthy(ctx)) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	httpapi.RegisterRoomsWithRunner(mux, roomManager, identityService, identityOptions, runner)
	httpapi.RegisterRoomVoice(mux, roomManager, identityService, identityOptions, voiceICE)
	httpapi.RegisterIdentity(mux, identityService, identityOptions)
	httpapi.RegisterProfile(mux, identityStore, identityService, identityOptions)
	httpapi.RegisterProgress(mux, progress.NewSQLite(db), identityService, identityOptions)
	httpapi.RegisterLayouts(mux, layouts.NewSQLite(db), identityService, identityOptions)
	var routes http.Handler = mux
	if *publicDeployment {
		routes = httpapi.LimitPublicTraffic(routes)
	}
	handlers := &handlerGroup{next: routes, beforeShutdown: roomManager.Stop}
	server := &http.Server{
		Addr:              *address,
		Handler:           handlers,
		BaseContext:       func(net.Listener) context.Context { return base },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      35 * time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    32 << 10,
	}
	listener, err := net.Listen("tcp", *address)
	if err != nil {
		log.Fatalf("Failed to listen for HTTP requests: %v", err)
	}
	log.Printf("Caminho API listening on http://%s", listener.Addr())
	serveHTTP(listener, server, handlers, cancelBase)
}

func serveHTTP(listener net.Listener, server *http.Server, handlers *handlerGroup, cancelBase context.CancelFunc) {
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- server.Serve(listener) }()
	signalContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return
		}
		log.Printf("HTTP server failed: %v", err)
	case <-signalContext.Done():
	}
	shutdownContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := shutdown(shutdownContext, server, handlers, cancelBase); err != nil {
		log.Printf("Failed to shut down HTTP server: %v", err)
	}
}
