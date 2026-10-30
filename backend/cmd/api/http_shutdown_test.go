package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/programs"
)

type observedListener struct {
	net.Listener
	closed chan struct{}
	once   sync.Once
}

func (l *observedListener) Close() error {
	err := l.Listener.Close()
	l.once.Do(func() { close(l.closed) })
	return err
}
func await[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("synchronization timeout")
		var zero T
		return zero
	}
}

func TestRealHTTPShutdown(t *testing.T) {
	for _, forced := range []bool{false, true} {
		t.Run(map[bool]string{false: "graceful", true: "deadline"}[forced], func(t *testing.T) {
			store, err := programs.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "test.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			observed := &observedListener{Listener: listener, closed: make(chan struct{})}
			base, cancel := context.WithCancel(context.Background())
			defer cancel()
			entered := make(chan context.Context, 1)
			release := make(chan struct{})
			var releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			defer unblock()
			handlers := &handlerGroup{next: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				entered <- r.Context()
				<-release
				_, _ = io.WriteString(w, "completed")
			})}
			server := &http.Server{Handler: handlers, BaseContext: func(net.Listener) context.Context { return base }}
			defer server.Close()
			serving := make(chan error, 1)
			go func() { serving <- server.Serve(observed) }()
			transport := &http.Transport{}
			defer transport.CloseIdleConnections()
			client := &http.Client{Transport: transport, Timeout: 10 * time.Second}
			response := make(chan error, 1)
			go func() {
				r, e := client.Get("http://" + listener.Addr().String())
				if e == nil {
					b, readErr := io.ReadAll(r.Body)
					r.Body.Close()
					e = readErr
					if e == nil && string(b) != "completed" {
						e = errors.New("unexpected response")
					}
				}
				response <- e
			}()
			requestContext := await(t, entered)
			ctx := context.Background()
			var stop context.CancelFunc
			if forced {
				ctx, stop = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer stop()
			}
			finished := make(chan error, 1)
			closedDB := make(chan struct{})
			go func() {
				e := shutdown(ctx, server, handlers, cancel)
				_ = store.Close()
				close(closedDB)
				finished <- e
			}()
			await(t, observed.closed)
			connection, dialErr := net.DialTimeout("tcp", listener.Addr().String(), time.Second)
			if dialErr == nil {
				connection.Close()
				t.Fatal("listener accepted a new connection during shutdown")
			}
			// Admission gate is checked independently of the already closed listener.
			rejected := httptest.NewRecorder()
			handlers.ServeHTTP(rejected, httptest.NewRequest("GET", "/", nil))
			if rejected.Code != 503 {
				t.Fatalf("admission status=%d", rejected.Code)
			}
			if forced {
				await(t, requestContext.Done())
				await(t, base.Done())
				if e := await(t, response); e == nil {
					t.Fatal("forced connection remained open")
				} else if timeout, ok := e.(net.Error); ok && timeout.Timeout() {
					t.Fatalf("client timed out instead of observing forced close: %v", e)
				}
			} else {
				select {
				case <-requestContext.Done():
					t.Fatal("graceful request cancelled early")
				default:
				}
			}
			select {
			case <-closedDB:
				t.Fatal("database closed before handler")
			default:
			}
			if _, e := store.List(context.Background(), 20, 0); e != nil {
				t.Fatalf("database prematurely unavailable: %v", e)
			}
			unblock()
			e := await(t, finished)
			if forced && !errors.Is(e, context.DeadlineExceeded) {
				t.Fatalf("shutdown error=%v", e)
			}
			if !forced {
				if e != nil {
					t.Fatal(e)
				}
				if e := await(t, response); e != nil {
					t.Fatal(e)
				}
			}
			await(t, closedDB)
			await(t, base.Done())
			if _, e := store.List(context.Background(), 20, 0); e == nil {
				t.Fatal("database still open")
			}
			if e := await(t, serving); !errors.Is(e, http.ErrServerClosed) {
				t.Fatal(e)
			}
		})
	}
}
