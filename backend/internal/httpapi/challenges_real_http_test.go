package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
	"github.com/ppp16bit/tcc-project/backend/internal/database"
	"github.com/ppp16bit/tcc-project/backend/internal/httpapi"
	"github.com/ppp16bit/tcc-project/backend/internal/programs"
)

func TestChallengesRealHTTPFlow(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "caminho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	catalog := challenges.NewSQLite(db)
	exercise := createHTTPChallenge(t, catalog, "Fluxo real")
	server := httptest.NewServer(httpapi.NewHandler(programs.NewSQLite(db), catalog))
	defer server.Close()

	request := func(method, path string, body any, status int) []byte {
		t.Helper()
		var reader io.Reader
		if body != nil {
			encoded, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			reader = bytes.NewReader(encoded)
		}
		httpRequest, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, reader)
		if err != nil {
			t.Fatal(err)
		}
		if body != nil {
			httpRequest.Header.Set("Content-Type", "application/json")
		}
		response, err := server.Client().Do(httpRequest)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		contents, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != status {
			t.Fatalf("%s %s status=%d body=%s", method, path, response.StatusCode, contents)
		}
		return contents
	}

	changes := map[string]any{
		"title": "Fluxo editado", "description": "Nova descrição", "initialSource": "exiba 2",
		"testCases": []map[string]any{{"inputs": []string{"x"}, "expectedOutput": "2\n"}},
	}
	path := "/api/challenges/" + exercise.ID
	request(http.MethodPost, "/api/challenges", changes, http.StatusMethodNotAllowed)
	request(http.MethodPut, path, changes, http.StatusMethodNotAllowed)
	request(http.MethodPatch, path+"/status", map[string]any{"status": "archived"}, http.StatusNotFound)
	listBody := request(http.MethodGet, "/api/challenges", nil, http.StatusOK)
	var list struct {
		Items []savedChallenge `json:"items"`
	}
	if err := json.Unmarshal(listBody, &list); err != nil || len(list.Items) != 1 || list.Items[0].ID != exercise.ID {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	detailBody := request(http.MethodGet, path, nil, http.StatusOK)
	var detail savedChallenge
	if err := json.Unmarshal(detailBody, &detail); err != nil || detail.Title != exercise.Title ||
		detail.Description != exercise.Description || detail.Status != "active" {
		t.Fatalf("detail=%+v err=%v", detail, err)
	}
}
