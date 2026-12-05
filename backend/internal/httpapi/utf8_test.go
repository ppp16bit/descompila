package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInvalidUTF8RejectedBeforeServices(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/execute", strings.NewReader("{\"source\":\"\xff\"}"))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	NewHandler(nil).ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid_json") {
		t.Fatal(w.Code, w.Body.String())
	}
	var got map[string]string
	if err := decodeSingleJSON(strings.NewReader(`{"source":"�"}`), &got); err != nil || got["source"] != "�" {
		t.Fatal(got, err)
	}
}
