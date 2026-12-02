package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/rooms"
)

func TestPublicDeploymentRequiresAccountAndClosesLegacyPrograms(t *testing.T) {
	options := IdentityOptions{SecureCookies: true, PublicDeployment: true}
	budget := execution.NewBudget(2)
	manager := rooms.NewManagerWithExecutionBudget(budget)
	t.Cleanup(func() { _ = manager.Shutdown(t.Context()) })
	mux := http.NewServeMux()
	mux.Handle("/", NewHandlerWithIdentity(nil, nil, nil, nil, options, budget))
	RegisterRoomsWithIdentity(mux, manager, nil, options)
	for _, tc := range []struct {
		method, path, origin string
		status               int
	}{
		{http.MethodGet, "/api/programs", "", http.StatusNotFound},
		{http.MethodGet, "/api/programs/sample", "", http.StatusNotFound},
		{http.MethodPost, "/api/challenges/sample/attempts", "", http.StatusUnauthorized},
		{http.MethodPost, "/api/rooms", "", http.StatusUnauthorized},
		{http.MethodGet, "/api/rooms-sync/sample", "https://other.example", http.StatusForbidden},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "https://caminho.example"+tc.path, nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, req)
			if response.Code != tc.status {
				t.Fatalf("HTTP %d, want %d", response.Code, tc.status)
			}
		})
	}
}

func TestPublicExecutionRateIsSharedAcrossToolsAndScopedToClient(t *testing.T) {
	handler := LimitPublicTraffic(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	send := func(path, address string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("X-Caminho-Client-IP", address)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	for range trafficPolicies[executionTraffic].burst {
		if response := send("/api/execute", "192.0.2.5"); response.Code != http.StatusNoContent {
			t.Fatalf("unexpected limit: %d", response.Code)
		}
	}
	if response := send("/api/challenges/example/evaluate", "192.0.2.5"); response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "" {
		t.Fatalf("shared limit: HTTP %d", response.Code)
	}
	if response := send("/api/execute", "192.0.2.6"); response.Code != http.StatusNoContent {
		t.Fatalf("different client: HTTP %d", response.Code)
	}
	for range trafficPolicies[sourceCheckTraffic].burst {
		if response := send("/api/check", "192.0.2.5"); response.Code != http.StatusNoContent {
			t.Fatalf("execution quota affected source checks: HTTP %d", response.Code)
		}
	}
	if response := send("/api/check", "192.0.2.5"); response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") != "1" {
		t.Fatalf("source check limit: HTTP %d, retry after %q", response.Code, response.Header().Get("Retry-After"))
	}
}
