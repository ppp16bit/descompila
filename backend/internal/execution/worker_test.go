package execution

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	caminho "github.com/ppp16bit/descompila/caminho"
)

func TestJobPreservesOutputAndEventEncoding(t *testing.T) {
	var output bytes.Buffer
	service := NewService(func(event caminho.Event) (any, error) { return event.Category, nil })
	if err := RunJob(strings.NewReader(`{"source":"escreva 2 + 3"}`), &output, service); err != nil {
		t.Fatal(err)
	}
	var result jobResult
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Error != "" || !result.Language.Succeeded() || result.Output != "5\n" || len(result.Events) == 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestJobPreservesDecisionObservations(t *testing.T) {
	var output bytes.Buffer
	service := NewService(func(event caminho.Event) (any, error) { return event.Category, nil })
	source := `{"source":"se 2 > 1:\n    escreva 1\nsenao:\n    escreva 0"}`
	if err := RunJob(strings.NewReader(source), &output, service); err != nil {
		t.Fatal(err)
	}
	var result jobResult
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Decisions) != 1 || result.Decisions[0].Line != 1 || !result.Decisions[0].Result {
		t.Fatalf("decision observations lost in worker result: %+v", result.Decisions)
	}
}

func TestRemoteRunnerPreservesTraceModesAndTruncation(t *testing.T) {
	service := NewService(func(event caminho.Event) (any, error) {
		if event.Category == caminho.EventDeclaration {
			return event.Declaration.Value.Text, nil
		}
		return event.Category, nil
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := RunJob(r.Body, w, service); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	runner := RemoteRunner{client: server.Client()}
	runner.client.Transport = workerTestTransport{baseURL: server.URL}
	const branch = "se 2 > 1:\n    escreva 3"
	for _, tt := range []struct {
		name      string
		context   context.Context
		decisions int
	}{
		{name: "disabled", context: WithoutTrace(t.Context())},
		{name: "decisions", context: WithDecisionObservations(t.Context()), decisions: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := runner.Execute(tt.context, branch, nil)
			if !result.Language.Succeeded() || result.Output != "3\n" || result.TraceTruncated || len(result.Events) != 0 || len(result.Decisions) != tt.decisions {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
	large := strings.Repeat("z", MaxSingleEventBytes)
	result := runner.Execute(t.Context(), "var s = \""+large+"\"\nescreva 3", nil)
	if !result.Language.Succeeded() || result.Output != "3\n" || !result.TraceTruncated || len(result.Events) != 1 {
		t.Fatalf("result output=%q truncated=%v events=%d", result.Output, result.TraceTruncated, len(result.Events))
	}
}

type workerTestTransport struct{ baseURL string }

func (transport workerTestTransport) RoundTrip(original *http.Request) (*http.Response, error) {
	request := original.Clone(original.Context())
	request.URL.Host = strings.TrimPrefix(transport.baseURL, "http://")
	return http.DefaultTransport.RoundTrip(request)
}

func TestExecutionRecoveryDoesNotExposePanicValue(t *testing.T) {
	service := NewService(func(event caminho.Event) (any, error) { panic("internal test marker") })
	result := service.Execute(t.Context(), "escreva 1", nil)
	if ClassifyError(result.Language) != ErrorExecution || result.Language.Succeeded() ||
		strings.Contains(result.Language.Err.Error(), "internal test marker") {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestWorkerReleasesSlotAfterChildStops(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the production worker runs on Linux")
	}
	dir := t.TempDir()
	child := filepath.Join(dir, "child")
	started := filepath.Join(dir, "started")
	if err := os.WriteFile(child, []byte("#!/bin/sh\nprintf ready > \"${0%/*}/started\"\nexec /bin/sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	budget := NewBudget(1)
	handler := NewWorker(child, budget)
	request := func(ctx context.Context) *http.Request {
		return httptest.NewRequest(http.MethodPost, "/execute", strings.NewReader(`{"source":"escreva 1"}`)).WithContext(ctx)
	}
	first := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		handler.ServeHTTP(first, request(t.Context()))
	}()
	deadline := time.Now().Add(RunTimeout)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("test child did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	second := httptest.NewRecorder()
	handler.ServeHTTP(second, request(t.Context()))
	if second.Code != http.StatusServiceUnavailable {
		t.Fatalf("second job: HTTP %d", second.Code)
	}
	select {
	case <-done:
	case <-time.After(RunTimeout + time.Second):
		t.Fatal("worker did not stop the child at the deadline")
	}
	if first.Code != http.StatusRequestTimeout {
		t.Fatalf("first job: HTTP %d", first.Code)
	}
	release := budget.TryAcquire()
	if release == nil {
		t.Fatal("terminated child retained its slot")
	}
	release()
}
