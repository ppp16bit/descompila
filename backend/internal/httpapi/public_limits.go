package httpapi

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	maxClientLimits = 4096
	clientLimitTTL  = 10 * time.Minute
)

type trafficClass int

const (
	regularTraffic trafficClass = iota
	credentialsTraffic
	executionTraffic
	roomCreationTraffic
	roomEntryTraffic
	sourceCheckTraffic
)

var trafficPolicies = [...]struct {
	rate  rate.Limit
	burst int
}{
	regularTraffic:      {30, 60},
	credentialsTraffic:  {rate.Every(5 * time.Second), 8},
	executionTraffic:    {rate.Every(2 * time.Second), 8},
	roomCreationTraffic: {rate.Every(30 * time.Second), 3},
	roomEntryTraffic:    {rate.Every(time.Second), 16},
	sourceCheckTraffic:  {3, 8},
}

type clientLimitKey struct {
	address netip.Addr
	class   trafficClass
}

type clientLimitEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type publicLimits struct {
	mu        sync.Mutex
	entries   map[clientLimitKey]clientLimitEntry
	nextSweep time.Time
}

// LimitPublicTraffic is for the API behind Caddy on the private Compose network.
// Caddy replaces X-Caminho-Client-IP with the client IP resolved at the proxy.
func LimitPublicTraffic(next http.Handler) http.Handler {
	limits := &publicLimits{entries: make(map[clientLimitKey]clientLimitEntry)}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		class := requestTrafficClass(r)
		if strings.HasPrefix(r.URL.Path, "/api/") && !limits.allow(clientLimitKey{
			address: publicClientAddress(r), class: class,
		}, time.Now()) {
			retryAfter := "30"
			if class == sourceCheckTraffic {
				retryAfter = "1"
			}
			w.Header().Set("Retry-After", retryAfter)
			w.Header().Set("Cache-Control", "no-store")
			writeError(w, http.StatusTooManyRequests, "request_rate_limited", "Aguarde um momento antes de tentar novamente.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requestTrafficClass(r *http.Request) trafficClass {
	path := r.URL.Path
	if path == "/api/rooms/join" || strings.HasPrefix(path, "/api/rooms-sync/") || strings.HasPrefix(path, "/api/rooms-voice/") {
		return roomEntryTraffic
	}
	if r.Method != http.MethodPost {
		return regularTraffic
	}
	switch {
	case path == "/api/check":
		return sourceCheckTraffic
	case path == "/api/auth/login" || path == "/api/auth/register":
		return credentialsTraffic
	case path == "/api/rooms":
		return roomCreationTraffic
	case path == "/api/execute", strings.HasSuffix(path, "/evaluate"), strings.HasSuffix(path, "/attempts"),
		strings.HasSuffix(path, "/executions"), strings.HasSuffix(path, "/continue"):
		return executionTraffic
	default:
		return regularTraffic
	}
}

func publicClientAddress(r *http.Request) netip.Addr {
	values := r.Header.Values("X-Caminho-Client-IP")
	var address netip.Addr
	if len(values) == 1 {
		address, _ = netip.ParseAddr(values[0])
	}
	if !address.IsValid() {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		address, _ = netip.ParseAddr(host)
	}
	address = address.Unmap().WithZone("")
	if address.Is6() {
		return netip.PrefixFrom(address, 64).Masked().Addr()
	}
	return address
}

func (p *publicLimits) allow(key clientLimitKey, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !now.Before(p.nextSweep) {
		for client, entry := range p.entries {
			if now.Sub(entry.lastSeen) >= clientLimitTTL {
				delete(p.entries, client)
			}
		}
		p.nextSweep = now.Add(time.Minute)
	}
	entry, exists := p.entries[key]
	if !exists {
		if len(p.entries) >= maxClientLimits {
			return false
		}
		policy := trafficPolicies[key.class]
		entry.limiter = rate.NewLimiter(policy.rate, policy.burst)
	}
	entry.lastSeen = now
	p.entries[key] = entry
	return entry.limiter.AllowN(now, 1)
}
