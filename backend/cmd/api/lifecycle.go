package main

import (
	"context"
	"net/http"
	"sync"
)

// The admission lock prevents Add racing with Wait after shutdown begins.
type handlerGroup struct {
	mu             sync.Mutex
	stopped        bool
	active         sync.WaitGroup
	next           http.Handler
	beforeShutdown func()
}

func (g *handlerGroup) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	if g.stopped {
		g.mu.Unlock()
		http.Error(w, "Servidor encerrando", 503)
		return
	}
	g.active.Add(1)
	g.mu.Unlock()
	defer g.active.Done()
	g.next.ServeHTTP(w, r)
}
func (g *handlerGroup) stop() { g.mu.Lock(); g.stopped = true; g.mu.Unlock() }
func shutdown(ctx context.Context, server *http.Server, handlers *handlerGroup, cancel context.CancelFunc) error {
	handlers.stop()
	if handlers.beforeShutdown != nil {
		handlers.beforeShutdown()
	}
	err := server.Shutdown(ctx)
	cancel()
	if err != nil {
		_ = server.Close()
	}
	handlers.active.Wait()
	return err
}
