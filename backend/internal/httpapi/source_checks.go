package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/execution"
)

const (
	sourceCheckTTL      = 30 * time.Second
	maxCachedChecks     = 64
	maxCachedCheckBytes = 16 << 10
)

var (
	errSourceCheckBusy        = errors.New("source checker is busy")
	errSourceCheckUnavailable = errors.New("source checker unavailable")
)

type cachedSourceCheck struct {
	body    []byte
	expires time.Time
}

type sourceCheckCall struct {
	digest  [sha256.Size]byte
	done    chan struct{}
	cancel  context.CancelFunc
	waiters int
	body    []byte
	err     error
}

type sourceChecks struct {
	checker execution.SourceChecker
	mu      sync.Mutex
	pending *sourceCheckCall
	cached  map[[sha256.Size]byte]cachedSourceCheck
}

func (s *sourceChecks) analyze(ctx context.Context, source string) ([]byte, error) {
	if s.checker == nil {
		return nil, errSourceCheckUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(source))
	s.mu.Lock()
	if cached, ok := s.cached[digest]; ok {
		if time.Now().Before(cached.expires) {
			s.mu.Unlock()
			return cached.body, nil
		}
		delete(s.cached, digest)
	}
	call := s.pending
	if call == nil {
		// A shared job belongs to all of its waiters, with its own deadline.
		job, cancel := context.WithTimeout(context.Background(), execution.RunTimeout)
		call = &sourceCheckCall{digest: digest, done: make(chan struct{}), cancel: cancel}
		s.pending = call
		go s.run(job, call, source)
	} else if call.digest != digest || call.waiters == 0 {
		s.mu.Unlock()
		return nil, errSourceCheckBusy
	}
	call.waiters++
	s.mu.Unlock()

	select {
	case <-call.done:
		return call.body, call.err
	case <-ctx.Done():
		s.mu.Lock()
		if s.pending == call {
			call.waiters--
			if call.waiters == 0 {
				call.cancel()
			}
		}
		s.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (s *sourceChecks) run(ctx context.Context, call *sourceCheckCall, source string) {
	defer call.cancel()
	defer func() {
		if recover() != nil {
			call.err = errSourceCheckUnavailable
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if call.err == nil {
			call.err = ctx.Err()
		}
		if call.err == nil && len(call.body) <= maxCachedCheckBytes {
			s.remember(call.digest, call.body)
		}
		s.pending = nil
		close(call.done)
	}()

	report, err := s.checker.Check(ctx, source)
	if err != nil {
		call.err = err
		return
	}
	call.body, call.err = json.Marshal(struct {
		LexicalDiagnostics   []sourceDiagnosticDTO `json:"lexicalDiagnostics"`
		SyntacticDiagnostics []sourceDiagnosticDTO `json:"syntacticDiagnostics"`
		SemanticDiagnostics  []sourceDiagnosticDTO `json:"semanticDiagnostics"`
	}{
		LexicalDiagnostics:   sourceDiagnostics(report.LexicalDiagnostics),
		SyntacticDiagnostics: sourceDiagnostics(report.SyntacticDiagnostics),
		SemanticDiagnostics:  sourceDiagnostics(report.SemanticDiagnostics),
	})
}

func (s *sourceChecks) remember(digest [sha256.Size]byte, body []byte) {
	now := time.Now()
	var oldestKey [sha256.Size]byte
	var oldest time.Time
	for key, cached := range s.cached {
		if !now.Before(cached.expires) {
			delete(s.cached, key)
			continue
		}
		if oldest.IsZero() || cached.expires.Before(oldest) {
			oldestKey, oldest = key, cached.expires
		}
	}
	if len(s.cached) >= maxCachedChecks {
		delete(s.cached, oldestKey)
	}
	if s.cached == nil {
		s.cached = make(map[[sha256.Size]byte]cachedSourceCheck)
	}
	s.cached[digest] = cachedSourceCheck{body, now.Add(sourceCheckTTL)}
}
