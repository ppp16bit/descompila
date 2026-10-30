package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestShutdownWaitsForHandlers(t *testing.T) {
	for _, expired := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "expired"}[expired], func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			done := make(chan struct{})
			base, cancel := context.WithCancel(context.Background())
			g := &handlerGroup{next: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { close(entered); <-release })}
			go g.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
			<-entered
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			if expired {
				stop()
			}
			go func() { _ = shutdown(ctx, &http.Server{}, g, cancel); close(done) }()
			<-base.Done()
			select {
			case <-done:
				t.Fatal("returned while handler active")
			default:
			}
			close(release)
			<-done
			w := httptest.NewRecorder()
			g.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			if w.Code != 503 {
				t.Fatal(w.Code)
			}
		})
	}
}
