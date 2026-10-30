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
	server := httptest.NewServer(httpapi.NewHandler(programs.NewSQLite(db), challenges.NewSQLite(db)))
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

	createdBody := request(http.MethodPost, "/api/challenges", map[string]any{
		"title": "Fluxo real", "description": "Descrição", "initialSource": "exiba 1",
		"testCases": []map[string]any{{"inputs": []string{}, "expectedOutput": "1\n"}},
	}, http.StatusCreated)
	var created savedChallenge
	if err := json.Unmarshal(createdBody, &created); err != nil || created.ID == "" {
		t.Fatalf("created=%+v err=%v", created, err)
	}
	request(http.MethodGet, "/api/challenges/"+created.ID, nil, http.StatusOK)
	updatedBody := request(http.MethodPut, "/api/challenges/"+created.ID, map[string]any{
		"title": "Fluxo editado", "description": "Nova descrição", "initialSource": "exiba 2",
		"testCases": []map[string]any{{"inputs": []string{"x"}, "expectedOutput": "2\n"}},
	}, http.StatusOK)
	var updated savedChallenge
	if err := json.Unmarshal(updatedBody, &updated); err != nil || updated.Title != "Fluxo editado" {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	request(http.MethodPatch, "/api/challenges/"+created.ID+"/status", map[string]any{"status": "archived"}, http.StatusOK)
	listBody := request(http.MethodGet, "/api/challenges?status=archived", nil, http.StatusOK)
	var list struct {
		Items []challengeSummaryDTOForTest `json:"items"`
	}
	if err := json.Unmarshal(listBody, &list); err != nil || len(list.Items) != 1 || list.Items[0].ID != created.ID {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	reactivatedBody := request(http.MethodPatch, "/api/challenges/"+created.ID+"/status", map[string]any{"status": "active"}, http.StatusOK)
	var reactivated savedChallenge
	if err := json.Unmarshal(reactivatedBody, &reactivated); err != nil || reactivated.Status != "active" {
		t.Fatalf("reactivated=%+v err=%v", reactivated, err)
	}
}

type challengeSummaryDTOForTest struct {
	ID string `json:"id"`
}
