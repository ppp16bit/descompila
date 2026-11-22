package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/execution"
	"github.com/ppp16bit/tcc-project/backend/internal/httpapi"
	"github.com/ppp16bit/tcc-project/backend/internal/programs"
)

func TestConcurrentHTTPInputsAreIsolated(t *testing.T) {
	handler := httpapi.NewHandler(nil)
	start := make(chan struct{})
	results := make(chan error, execution.MaxConcurrentRuns)
	for i := 0; i < cap(results); i++ {
		go func(i int) {
			value := fmt.Sprintf("entrada %d", i)
			inputs := []string{value}
			for j := 0; j < i; j++ {
				inputs = append(inputs, "unused")
			}
			body, _ := json.Marshal(map[string]any{"source": "var x: texto\nleia x\nexiba x\n", "inputs": inputs})
			req := httptest.NewRequest("POST", "/api/execute", strings.NewReader(string(body)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			<-start
			handler.ServeHTTP(rec, req)
			var got struct {
				Output                          string
				Succeeded                       bool
				InputsConsumed, InputsRemaining int
			}
			err := json.Unmarshal(rec.Body.Bytes(), &got)
			if err == nil && (rec.Code != 200 || !got.Succeeded || got.Output != value+"\n" || got.InputsConsumed != 1 || got.InputsRemaining != i) {
				err = fmt.Errorf("request %d: status=%d response=%s", i, rec.Code, rec.Body.String())
			}
			results <- err
		}(i)
	}
	close(start)
	for i := 0; i < cap(results); i++ {
		select {
		case err := <-results:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("requests did not finish")
		}
	}
}

type failingStore struct{}

var privateStoreError = errors.New("SQL SELECT secret FROM programs: /private/data/caminho.db: internal driver detail")

func (failingStore) Create(context.Context, programs.Values) (programs.Program, error) {
	return programs.Program{}, privateStoreError
}
func (failingStore) Get(context.Context, string) (programs.Program, error) {
	return programs.Program{}, privateStoreError
}
func (failingStore) List(context.Context, int, int) ([]programs.Summary, error) {
	return nil, privateStoreError
}
func (failingStore) Update(context.Context, string, programs.Values) (programs.Program, error) {
	return programs.Program{}, privateStoreError
}
func (failingStore) Delete(context.Context, string) error { return privateStoreError }

func TestStoreFailuresExposeOnlyPublicError(t *testing.T) {
	handler := httpapi.NewHandler(failingStore{})
	for _, test := range []struct{ method, path string }{{"POST", "/api/programs"}, {"GET", "/api/programs"}, {"GET", "/api/programs/id"}, {"PUT", "/api/programs/id"}, {"DELETE", "/api/programs/id"}} {
		t.Run(test.method+test.path, func(t *testing.T) {
			rec := serve(t, handler, test.method, test.path, `{"name":"Draft","source":""}`)
			var got map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if rec.Code != 500 || len(got) != 2 || got["code"] != "internal_error" || got["message"] != "Não foi possível concluir a operação." {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}
