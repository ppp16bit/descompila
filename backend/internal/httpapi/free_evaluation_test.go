package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/httpapi"
)

func TestFreeEvaluationComparesIndependentCases(t *testing.T) {
	handler := httpapi.NewHandler(nil)
	response := serve(t, handler, http.MethodPost, "/api/free/evaluate", `{
		"source":"var valor: numero\nleia valor\nescreva valor * 2",
		"cases":[{"inputs":["2"],"expectedOutput":"4\n"},{"inputs":["3"],"expectedOutput":"7\n"}]
	}`)
	var body struct {
		Source      string `json:"source"`
		State       string `json:"state"`
		PassedCount int    `json:"passedCount"`
		TotalCount  int    `json:"totalCount"`
		Cases       []struct {
			Inputs         []string `json:"inputs"`
			ExpectedOutput string   `json:"expectedOutput"`
		} `json:"cases"`
		Results []struct {
			Index           int    `json:"index"`
			Status          string `json:"status"`
			Output          string `json:"output"`
			FirstDifference *struct {
				Line     int    `json:"line"`
				Expected string `json:"expected"`
				Received string `json:"received"`
			} `json:"firstDifference"`
		} `json:"results"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || body.State != "completed" || body.PassedCount != 1 || body.TotalCount != 2 ||
		len(body.Cases) != 2 || body.Cases[1].Inputs[0] != "3" || len(body.Results) != 2 ||
		body.Results[0].Index != 0 || body.Results[0].Status != "passed" || body.Results[0].Output != "4\n" ||
		body.Results[1].Index != 1 || body.Results[1].Status != "wrong_output" || body.Results[1].Output != "6\n" ||
		body.Results[1].FirstDifference == nil || body.Results[1].FirstDifference.Line != 1 ||
		body.Results[1].FirstDifference.Expected != "7" || body.Results[1].FirstDifference.Received != "6" {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFreeEvaluationRequiresValidCases(t *testing.T) {
	handler := httpapi.NewHandler(nil)
	for _, item := range []struct {
		body string
		code string
	}{
		{`{"source":""}`, "missing_test_cases"},
		{`{"source":"","cases":[]}`, "missing_test_cases"},
		{`{"source":"","cases":null}`, "invalid_test_cases"},
		{`{"source":"","cases":[{"inputs":[]}]}`, "invalid_test_case"},
		{`{"source":"","cases":[{"inputs":[],"expectedOutput":"","extra":1}]}`, "invalid_test_cases"},
	} {
		response := serve(t, handler, http.MethodPost, "/api/free/evaluate", item.body)
		if response.Code != http.StatusBadRequest || !containsErrorCode(response.Body.Bytes(), item.code) {
			t.Fatalf("status=%d want=%s body=%s", response.Code, item.code, response.Body.String())
		}
	}
}

func containsErrorCode(body []byte, code string) bool {
	var parsed struct {
		Code string `json:"code"`
	}
	return json.Unmarshal(body, &parsed) == nil && parsed.Code == code
}
