package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInvalidUTF8RejectedBeforeServices(t *testing.T) {
	for _, method := range []string{"POST", "PUT"} {
		for _, path := range []string{"/api/programs", "/api/programs/id", "/api/execute"} {
			if method == "PUT" && path != "/api/programs/id" || method == "POST" && path == "/api/programs/id" {
				continue
			}
			r := httptest.NewRequest(method, path, strings.NewReader("{\"source\":\"\xff\"}"))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			NewHandler(nil).ServeHTTP(w, r)
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid_json") {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	}
	var got map[string]string
	if err := decodeSingleJSON(strings.NewReader(`{"source":"�"}`), &got); err != nil || got["source"] != "�" {
		t.Fatal(got, err)
	}
}
