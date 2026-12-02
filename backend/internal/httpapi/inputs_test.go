package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/httpapi"
)

func TestHTTPInputsAbsentAndEmpty(t *testing.T) {
	for _, body := range []string{
		`{"source":"var nome: texto\nleia nome\n"}`,
		`{"source":"var nome: texto\nleia nome\n","inputs":[]}`,
	} {
		status, got := request(t, body, nil)
		if status != 422 || got.Error == nil || got.Error.Code != "input_exhausted" || got.InputsConsumed != 0 || got.InputsRemaining != 0 {
			t.Fatalf("body=%s status=%d response=%+v", body, status, got)
		}
	}
}

func TestHTTPReadsPrimitiveTypesAndPreservesText(t *testing.T) {
	program := "var n: numero\nvar t: texto\nvar b: logico\nleia n\nleia t\nleia b\nescreva n\nescreva t\nescreva b\n"
	status, got := sourceInputs(t, program, []string{" 10.5 ", "  Olá \nMundo  ", " verdadeiro\n"}, nil)
	if status != 200 || !got.Succeeded || got.Error != nil || got.InputsConsumed != 3 || got.InputsRemaining != 0 || got.Output != "10.5\n  Olá \nMundo  \nverdadeiro\n" {
		t.Fatalf("status=%d response=%+v", status, got)
	}

	status, got = sourceInputs(t, "var vazio: texto\nleia vazio\nescreva vazio\n", []string{""}, nil)
	if status != 200 || !got.Succeeded || got.Output != "\n" || got.InputsConsumed != 1 {
		t.Fatalf("empty text: status=%d response=%+v", status, got)
	}
}

func TestHTTPInputsFollowDynamicExecutionOrder(t *testing.T) {
	program := "var executar: logico\nvar valor: numero\nleia executar\nse executar:\n    para i em 1..3:\n        leia valor\n        escreva valor\n"
	status, got := sourceInputs(t, program, []string{"verdadeiro", "10", "20", "30"}, nil)
	if status != 200 || !got.Succeeded || got.Output != "10\n20\n30\n" || got.InputsConsumed != 4 || got.InputsRemaining != 0 {
		t.Fatalf("status=%d response=%+v", status, got)
	}

	status, got = sourceInputs(t, program, []string{"falso", "não usada"}, nil)
	if status != 200 || !got.Succeeded || got.Output != "" || got.InputsConsumed != 1 || got.InputsRemaining != 1 {
		t.Fatalf("skipped loop: status=%d response=%+v", status, got)
	}
}

func TestHTTPInputExhaustionPreservesEarlierEffects(t *testing.T) {
	program := "var a: texto\nvar b: texto\nescreva \"antes\"\nleia a\nescreva a\nleia b\nescreva \"depois\"\n"
	status, got := sourceInputs(t, program, []string{"primeira"}, nil)
	if status != 422 || got.Error == nil || got.Error.Code != "input_exhausted" || got.Succeeded || got.Output != "antes\nprimeira\n" || got.InputsConsumed != 1 || got.InputsRemaining != 0 {
		t.Fatalf("status=%d response=%+v", status, got)
	}
	requested := 0
	completed := 0
	for _, event := range got.Events {
		switch event.Category {
		case "read_requested":
			requested++
		case "read_completed":
			completed++
		}
	}
	if requested != 2 || completed != 1 {
		t.Fatalf("read events requested=%d completed=%d", requested, completed)
	}
}

func TestHTTPUnusedAndInvalidInputs(t *testing.T) {
	status, got := sourceInputs(t, "var n: numero\nleia n\nescreva n\n", []string{"12", "sobra", ""}, nil)
	if status != 200 || !got.Succeeded || got.InputsConsumed != 1 || got.InputsRemaining != 2 || got.Output != "12\n" {
		t.Fatalf("unused inputs: status=%d response=%+v", status, got)
	}

	status, got = sourceInputs(t, "var n: numero\nleia n\nescreva \"não deve executar\"\n", []string{"abc", "sobra"}, nil)
	if status != 200 || got.Succeeded || got.Error != nil || len(got.RuntimeDiagnostics) != 1 || got.Output != "" || got.InputsConsumed != 1 || got.InputsRemaining != 1 {
		t.Fatalf("invalid conversion: status=%d response=%+v", status, got)
	}
}

func TestHTTPInvalidInputJSONForms(t *testing.T) {
	for _, body := range []string{
		`{"source":"escreva 1","inputs":null}`,
		`{"source":"escreva 1","inputs":"10"}`,
		`{"source":"escreva 1","inputs":{}}`,
		`{"source":"escreva 1","inputs":[10]}`,
		`{"source":"escreva 1","inputs":["10",false]}`,
	} {
		status, got := rawAPIError(t, body)
		if status != 400 || got.Code != "invalid_inputs" || got.Message == "" {
			t.Fatalf("body=%s status=%d error=%+v", body, status, got)
		}
	}
}

func TestHTTPInputLimits(t *testing.T) {
	t.Run("exact count", func(t *testing.T) {
		inputs := make([]string, execution.MaxInputs)
		status, got := sourceInputs(t, "escreva 1\n", inputs, nil)
		if status != 200 || !got.Succeeded || got.InputsRemaining != execution.MaxInputs {
			t.Fatalf("status=%d response=%+v", status, got)
		}
	})
	t.Run("too many", func(t *testing.T) {
		inputs := make([]string, execution.MaxInputs+1)
		status, got := rawInputsError(t, "escreva 1\n", inputs)
		if status != 413 || got.Code != "too_many_inputs" {
			t.Fatalf("status=%d error=%+v", status, got)
		}
	})
	t.Run("exact item and unicode bytes", func(t *testing.T) {
		input := strings.Repeat("á", execution.MaxInputBytes/2)
		status, got := sourceInputs(t, "var t: texto\nleia t\n", []string{input}, nil)
		if status != 200 || !got.Succeeded || got.InputsConsumed != 1 {
			t.Fatalf("status=%d response=%+v", status, got)
		}
	})
	t.Run("item too large in bytes", func(t *testing.T) {
		input := strings.Repeat("á", execution.MaxInputBytes/2+1)
		status, got := rawInputsError(t, "escreva 1\n", []string{input})
		if status != 413 || got.Code != "input_too_large" {
			t.Fatalf("status=%d error=%+v", status, got)
		}
	})
	t.Run("exact total", func(t *testing.T) {
		inputs := make([]string, execution.MaxTotalInputBytes/execution.MaxInputBytes)
		for index := range inputs {
			inputs[index] = strings.Repeat("x", execution.MaxInputBytes)
		}
		status, got := sourceInputs(t, "escreva 1\n", inputs, nil)
		if status != 200 || !got.Succeeded || got.InputsRemaining != len(inputs) {
			t.Fatalf("status=%d response=%+v", status, got)
		}
	})
	t.Run("total too large", func(t *testing.T) {
		inputs := make([]string, execution.MaxTotalInputBytes/execution.MaxInputBytes+1)
		for index := range inputs {
			inputs[index] = strings.Repeat("x", execution.MaxInputBytes)
		}
		status, got := rawInputsError(t, "escreva 1\n", inputs)
		if status != 413 || got.Code != "inputs_too_large" {
			t.Fatalf("status=%d error=%+v", status, got)
		}
	})
}

func TestHTTPDiagnosticsDoNotConsumeInputs(t *testing.T) {
	for _, program := range []string{"escreva @\n", "var =\n", "escreva ausente\n"} {
		status, got := sourceInputs(t, program, []string{"guardada"}, nil)
		if status != 200 || got.Started || got.InputsConsumed != 0 || got.InputsRemaining != 1 {
			t.Fatalf("program=%q status=%d response=%+v", program, status, got)
		}
	}
}

func TestHTTPInputStateIsIsolatedPerRequest(t *testing.T) {
	program := "var t: texto\nleia t\nescreva t\n"
	for _, input := range []string{"primeira", "segunda"} {
		status, got := sourceInputs(t, program, []string{input}, nil)
		if status != 200 || got.Output != input+"\n" || got.InputsConsumed != 1 || got.InputsRemaining != 0 {
			t.Fatalf("input=%q status=%d response=%+v", input, status, got)
		}
	}
}

func TestHTTPCancelledBeforeReadDoesNotConsume(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	status, got := sourceInputs(t, "var t: texto\nleia t\n", []string{"guardada"}, ctx)
	if status != 408 || !got.Cancelled || got.Error == nil || got.Error.Code != "cancelled" || got.InputsConsumed != 0 || got.InputsRemaining != 1 {
		t.Fatalf("status=%d response=%+v", status, got)
	}
}

func TestHTTPInputAccountingWithExistingQuota(t *testing.T) {
	text := strings.Repeat("a", execution.MaxOutputBytes/2-1)
	program := "var t: texto\nleia t\nvar s = \"" + text + "\"\nescreva s\nescreva s\n"
	status, got := sourceInputs(t, program, []string{"entregue", "sobra"}, nil)
	if status != 422 || got.Error == nil || got.Error.Code != "output_limit_exceeded" || got.InputsConsumed != 1 || got.InputsRemaining != 1 {
		t.Fatalf("status=%d response=%+v", status, got)
	}
}

type rawError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func rawAPIError(t *testing.T, body string) (int, rawError) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/api/execute", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	httpapi.NewHandler(nil).ServeHTTP(w, r)
	var got rawError
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode error response: %v; body=%s", err, w.Body.String())
	}
	return w.Code, got
}

func rawInputsError(t *testing.T, source string, inputs []string) (int, rawError) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"source": source, "inputs": inputs})
	if err != nil {
		t.Fatal(err)
	}
	return rawAPIError(t, string(body))
}
