// Package collabproof retains the original unauthenticated, local regression
// harness. Its document and transport are shared with the managed rooms.
package collabproof

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sync"

	"github.com/ppp16bit/tcc-project/backend/internal/httpapi"
	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
)

const (
	MaxRooms        = rooms.MaxRooms
	MaxConnections  = rooms.MaxConnections
	MaxMessageBytes = rooms.MaxMessageBytes
	SendQueue       = rooms.SendQueue
)

var roomID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

type Server struct {
	mu          sync.Mutex
	docs        map[string]*rooms.Document
	connections int
	sequence    int
	closed      bool
	active      sync.WaitGroup
	mux         *http.ServeMux
}

func New() *Server {
	s := &Server{docs: map[string]*rooms.Document{}, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /api/collab-proof/ws/{room}", s.socket)
	s.mux.HandleFunc("GET /api/collab-proof/rooms/{room}", s.source)
	return s
}
func (s *Server) socket(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("room")
	if !roomID.MatchString(id) {
		http.Error(w, "invalid room", 400)
		return
	}
	s.mu.Lock()
	if s.closed || s.connections >= MaxConnections {
		s.mu.Unlock()
		http.Error(w, "unavailable", 503)
		return
	}
	doc := s.docs[id]
	if doc == nil {
		if len(s.docs) >= MaxRooms {
			s.mu.Unlock()
			http.Error(w, "quota", 503)
			return
		}
		doc = rooms.NewDocument()
		s.docs[id] = doc
	}
	s.sequence++
	peer, err := doc.Add(fmt.Sprint(s.sequence), "Anonymous", "#0672c8", 0)
	if err != nil {
		s.mu.Unlock()
		http.Error(w, "quota", 503)
		return
	}
	s.connections++
	s.active.Add(1)
	s.mu.Unlock()
	defer func() { doc.Remove(peer); s.mu.Lock(); s.connections--; s.mu.Unlock(); s.active.Done() }()
	httpapi.ServeCollaborationSocket(w, r, doc, peer, false)
}
func (s *Server) source(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	doc := s.docs[r.PathValue("room")]
	s.mu.Unlock()
	if doc == nil {
		http.Error(w, "not found", 404)
		return
	}
	source, err := doc.Source()
	if err != nil {
		http.Error(w, "unavailable", 503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Source string `json:"source"`
	}{source})
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	for _, doc := range s.docs {
		doc.Close()
	}
	s.mu.Unlock()
	done := make(chan struct{})
	go func() { s.active.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
