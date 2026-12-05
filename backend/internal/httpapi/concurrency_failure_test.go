package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/httpapi"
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
			body, _ := json.Marshal(map[string]any{"source": "var x: texto\nleia x\nescreva x\n", "inputs": inputs})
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
