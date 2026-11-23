package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"syscall"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/execution"
)

func serveWorker(path string, budget *execution.Budget) {
	executable, err := os.Executable()
	if err != nil {
		log.Fatalf("Failed to resolve worker executable: %v", err)
	}
	listener, err := listenWorkerSocket(path)
	if err != nil {
		log.Fatalf("Failed to open worker socket: %v", err)
	}
	defer listener.Close()
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	handlers := &handlerGroup{next: execution.NewWorker(executable, budget)}
	server := &http.Server{
		Handler: handlers, BaseContext: func(net.Listener) context.Context { return base },
		ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 4 * time.Second, WriteTimeout: 6 * time.Second,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10,
	}
	log.Print("Caminho execution worker ready")
	serveHTTP(listener, server, handlers, cancel)
}

func listenWorkerSocket(path string) (net.Listener, error) {
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("worker path already exists and is not a socket")
		}
		connection, dialErr := net.DialTimeout("unix", path, 500*time.Millisecond)
		if dialErr == nil {
			_ = connection.Close()
			return nil, errors.New("worker socket already in use")
		}
		if !errors.Is(dialErr, syscall.ECONNREFUSED) {
			return nil, dialErr
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = listener.Close()
		return nil, err
	}
	return listener, nil
}
