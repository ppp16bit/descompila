package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/database"
	"github.com/ppp16bit/descompila/backend/internal/progress"
)

func TestIdentityRoutesFromAPIEntryPoint(t *testing.T) {
	if path := os.Getenv("CAMINHO_TEST_IDENTITY_DB"); path != "" {
		os.Args = []string{"api", "-addr", "127.0.0.1:0", "-db", path}
		main()
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	databasePath := filepath.Join(t.TempDir(), "startup.db")
	seed, err := database.OpenSQLite(ctx, databasePath)
	if err != nil {
		t.Fatal(err)
	}
	exercise, err := challenges.NewSQLite(seed).Create(ctx, challenges.Values{
		Title:       "Exercício do teste de integração",
		Description: "Escreva 7.",
		TestCases:   []challenges.TestCase{{ExpectedOutput: "7\n"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO legacy_records (source_table,payload_json) VALUES
		 ('room_records',json_object('id','orphan-room','state','open')),
		 ('room_executions',json_object('id','orphan-run','room_id','orphan-room','state','running'))`,
		`INSERT INTO challenges (id,title,description,initial_source,status,created_at,updated_at,catalog_key,catalog_visible)
		 VALUES ('class-challenge','Desafio privado','','','active','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z','hello',0)`,
	} {
		if _, err := seed.SQL().ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestIdentityRoutesFromAPIEntryPoint$")
	cmd.Env = append(os.Environ(), "CAMINHO_TEST_IDENTITY_DB="+databasePath)
	logs, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Signal(os.Interrupt)
		if err := cmd.Wait(); err != nil && ctx.Err() == nil {
			t.Errorf("API subprocess: %v", err)
		}
	}()
	addresses := make(chan string, 1)
	go func() {
		defer close(addresses)
		scanner := bufio.NewScanner(logs)
		for scanner.Scan() {
			_, tail, found := strings.Cut(scanner.Text(), "Caminho API listening on ")
			if found {
				address, _, _ := strings.Cut(tail, " ")
				addresses <- address
				return
			}
		}
	}()
	var address string
	select {
	case address = <-addresses:
		if address == "" {
			t.Fatal("API exited before listening")
		}
	case <-ctx.Done():
		t.Fatal("API startup timed out", ctx.Err())
	}
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Post(address+"/api/auth/register", "application/json", strings.NewReader(`{"name":"Ana","password":"uma senha longa <3","role":"aluno"}`))
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 201 || !strings.Contains(string(data), `"name":"Ana"`) {
		t.Fatal("registration was not composed in cmd/api", response.StatusCode, string(data), err)
	}
	var registered struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(data, &registered); err != nil {
		t.Fatal(err)
	}
	response, err = client.Post(address+"/api/auth/login", "application/json", strings.NewReader(`{"name":"Ana","password":"uma senha longa <3"}`))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != 200 || len(response.Cookies()) != 1 || !response.Cookies()[0].HttpOnly {
		t.Fatal("login was not composed in cmd/api", response.StatusCode)
	}
	cookie := response.Cookies()[0]
	response, err = client.Get(address + "/api/challenges?status=all")
	if err != nil {
		t.Fatal(err)
	}
	data, err = io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 200 {
		t.Fatal("catalog list", response.StatusCode, string(data), err)
	}
	var catalog struct {
		Total int `json:"total"`
		Items []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil || catalog.Total != 31 || len(catalog.Items) == 0 || catalog.Items[0].Title != "Olá, mundo!" {
		t.Fatal("startup catalog", string(data), err)
	}
	response, err = client.Get(address + "/api/challenges/" + exercise.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err = io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 200 || !strings.Contains(string(data), `"status":"archived"`) ||
		!strings.Contains(string(data), exercise.Title) {
		t.Fatal("legacy challenge was not preserved and archived", response.StatusCode, string(data), err)
	}
	request, err := http.NewRequest("POST", address+"/api/challenges/"+catalog.Items[0].ID+"/attempts", strings.NewReader(`{"source":"escreva \"Olá, mundo\""}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(cookie)
	response, err = client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	data, err = io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 201 {
		t.Fatal("attributed attempt", response.StatusCode, string(data), err)
	}
	var attempt struct {
		Author *struct {
			UserID string `json:"userId"`
		} `json:"author"`
	}
	if err := json.Unmarshal(data, &attempt); err != nil || attempt.Author == nil || attempt.Author.UserID != registered.User.ID {
		t.Fatal("authorship was not composed in cmd/api", string(data), err)
	}
	callAPI := func(method, path, token, body string, want int) []byte {
		t.Helper()
		var input io.Reader
		if body != "" {
			input = strings.NewReader(body)
		}
		request, err := http.NewRequest(method, address+path, input)
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(cookie)
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != want {
			t.Fatalf("%s %s: %d %s %v", method, path, response.StatusCode, data, err)
		}
		return data
	}
	var personal struct {
		Summary progress.Summary `json:"summary"`
	}
	if err := json.Unmarshal(callAPI("GET", "/api/me/progress", "", "", 200), &personal); err != nil ||
		personal.Summary.ChallengeCount != catalog.Total || personal.Summary.SolvedChallengeCount != 1 ||
		personal.Summary.ByDifficulty.Easy.Solved != 1 {
		t.Fatal("cmd/api did not expose progress from the real attempt", personal, err)
	}
	var defaultLayout struct {
		Context string          `json:"context"`
		Layout  json.RawMessage `json:"layout"`
	}
	if err := json.Unmarshal(callAPI("GET", "/api/me/layouts/free", "", "", 200), &defaultLayout); err != nil ||
		defaultLayout.Context != "free" || string(defaultLayout.Layout) != "null" {
		t.Fatal("cmd/api did not expose the default layout", defaultLayout, err)
	}
	var room struct {
		RoomID     string `json:"roomId"`
		AccessCode string `json:"accessCode"`
	}
	if err := json.Unmarshal(callAPI("POST", "/api/rooms", "", `{"title":"Aula"}`, 201), &room); err != nil {
		t.Fatal(err)
	}
	var membership struct {
		ResumeToken string `json:"resumeToken"`
	}
	if err := json.Unmarshal(callAPI("POST", "/api/rooms/join", "", `{"accessCode":"`+room.AccessCode+`"}`, 200), &membership); err != nil {
		t.Fatal(err)
	}
	base := "/api/rooms/" + room.RoomID
	messageJSON := `{"clientMessageId":"message-startup-01","text":"Mensagem real da API"}`
	var sent struct {
		Message struct {
			ID       string  `json:"id"`
			Sequence uint64  `json:"sequence"`
			UserID   *string `json:"userId"`
		} `json:"message"`
		Duplicate bool `json:"duplicate"`
	}
	if err := json.Unmarshal(callAPI("POST", base+"/messages", membership.ResumeToken, messageJSON, 201), &sent); err != nil || sent.Message.ID == "" || sent.Message.Sequence != 1 || sent.Message.UserID == nil || *sent.Message.UserID != registered.User.ID || sent.Duplicate {
		t.Fatal("chat not composed in main", sent, err)
	}
	var repeated struct {
		Duplicate bool `json:"duplicate"`
	}
	if err := json.Unmarshal(callAPI("POST", base+"/messages", membership.ResumeToken, messageJSON, 200), &repeated); err != nil || !repeated.Duplicate {
		t.Fatal("main lost message idempotency", err)
	}
	var run struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(callAPI("POST", base+"/executions", membership.ResumeToken, `{"expectedSource":"","inputsRevision":0}`, 202), &run); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	finished := false
	for time.Now().Before(deadline) {
		var result struct {
			Status struct {
				State string `json:"state"`
			} `json:"status"`
		}
		if err := json.Unmarshal(callAPI("GET", base+"/executions/"+run.ID, "", "", 200), &result); err != nil {
			t.Fatal(err)
		}
		if result.Status.State == "finished" {
			finished = true
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !finished {
		t.Fatal("main did not finish shared execution")
	}
	callAPI("POST", base+"/close", "", "", 200)
	callAPI("POST", base+"/leave", membership.ResumeToken, "", 204)
	callAPI("GET", base+"/messages", membership.ResumeToken, "", 404)
	callAPI("GET", "/api/rooms/owned", "", "", 404)
	callAPI("GET", "/api/rooms/orphan-room/history", "", "", 404)

	// Startup and live rooms leave the archived data intact.
	check, err := database.OpenSQLite(ctx, databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	var recordCount int
	var roomState, runState string
	err = check.SQL().QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM legacy_records),
		(SELECT json_extract(payload_json,'$.state') FROM legacy_records WHERE source_table='room_records'),
		(SELECT json_extract(payload_json,'$.state') FROM legacy_records WHERE source_table='room_executions')`).
		Scan(&recordCount, &roomState, &runState)
	if err != nil || recordCount != 2 || roomState != "open" || runState != "running" {
		t.Fatal("temporary rooms changed archived data", recordCount, roomState, runState, err)
	}
	var title, status string
	err = check.SQL().QueryRowContext(ctx, `SELECT title,status FROM challenges WHERE id='class-challenge'`).Scan(&title, &status)
	if err != nil || title != "Desafio privado" || status != "active" {
		t.Fatal("catalog sync changed archived challenge", title, status, err)
	}
}
