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

	"github.com/ppp16bit/tcc-project/backend/internal/database"
	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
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
	history := rooms.NewSQLite(seed)
	if err := history.CreateRoom(ctx, rooms.Record{ID: "orphan-room", InstanceID: "previous-instance", CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if err := history.CreateExecution(ctx, "orphan-room", rooms.RoomExecution{
		Status:   rooms.ExecutionStatus{ID: "orphan-run", ParticipantID: "guest", ParticipantName: "Original", CreatedAt: time.Now().UTC()},
		Snapshot: rooms.ExecutionSnapshot{Source: "# snapshot original", Inputs: []string{}},
	}); err != nil {
		t.Fatal(err)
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
			_, tail, found := strings.Cut(scanner.Text(), "Caminho API em ")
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
	response, err = client.Post(address+"/api/challenges", "application/json", strings.NewReader(`{"title":"Dobro","description":"Mostre 10.","initialSource":"","testCases":[{"inputs":[],"expectedOutput":"10\n"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	data, err = io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 201 {
		t.Fatal("challenge creation", response.StatusCode, string(data), err)
	}
	var challenge struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &challenge); err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest("POST", address+"/api/challenges/"+challenge.ID+"/attempts", strings.NewReader(`{"source":"exiba 10"}`))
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
	var progress struct {
		Summary struct {
			ChallengeCount       int `json:"challengeCount"`
			SolvedChallengeCount int `json:"solvedChallengeCount"`
			Counts               struct {
				PassedAttemptCount int `json:"passedAttemptCount"`
			} `json:"counts"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(callAPI("GET", "/api/me/progress", "", "", 200), &progress); err != nil ||
		progress.Summary.ChallengeCount != 1 || progress.Summary.SolvedChallengeCount != 1 || progress.Summary.Counts.PassedAttemptCount != 1 {
		t.Fatal("cmd/api did not expose progress from the real attempt", progress, err)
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
	// Inspect only this test's DB: proves cmd/api uses durable storage rather
	// than an isolated test handler with an in-memory manager.
	check, err := database.OpenSQLite(ctx, databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	history = rooms.NewSQLite(check)
	stored, err := history.GetExecution(ctx, room.RoomID, run.ID)
	if err != nil || stored.Status.UserID != registered.User.ID || stored.Status.State != "finished" || stored.Result == nil {
		t.Fatal("room persistence missing from main", stored, err)
	}
	closed, err := history.GetRoom(ctx, room.RoomID)
	if err != nil || closed.State != "closed" || closed.OwnerUserID != registered.User.ID {
		t.Fatal(closed, err)
	}
	messages, err := history.ListMessages(ctx, room.RoomID, 0, 20)
	if err != nil || len(messages.Items) != 1 || messages.Items[0].ID != sent.Message.ID || messages.Items[0].Text != "Mensagem real da API" || messages.Items[0].UserID != registered.User.ID {
		t.Fatal("main did not persist chat", messages, err)
	}
	orphan, err := history.GetExecution(ctx, "orphan-room", "orphan-run")
	if err != nil || orphan.Status.State != "interrupted" || orphan.Status.CancellationReason != "server_restarted" || orphan.Result != nil || orphan.Snapshot.Source != "# snapshot original" {
		t.Fatal("startup recovery missing from main", orphan, err)
	}
}
