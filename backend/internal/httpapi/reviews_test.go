package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/database"
	"github.com/ppp16bit/descompila/backend/internal/httpapi"
)

func createCompletedAttemptHTTP(t *testing.T, handler http.Handler, challengeID, source string) savedAttempt {
	t.Helper()
	body, err := json.Marshal(map[string]string{"source": source})
	if err != nil {
		t.Fatal(err)
	}
	response := serve(t, handler, http.MethodPost, "/api/challenges/"+challengeID+"/attempts", string(body))
	if response.Code != http.StatusCreated {
		t.Fatalf("create attempt status=%d body=%s", response.Code, response.Body.String())
	}
	return decodeAttempt(t, response.Body.String())
}

func decodeReview(t *testing.T, body []byte) savedReview {
	t.Helper()
	var review savedReview
	if err := json.Unmarshal(body, &review); err != nil {
		t.Fatalf("decode review: %v body=%s", err, body)
	}
	return review
}

func TestReviewHTTPCreateUpdateAndAttemptProjection(t *testing.T) {
	handler, db, challengeStore := newAttemptsHandler(t, filepath.Join(t.TempDir(), "caminho.db"))
	defer db.Close()
	_, cookie := attemptTestSession(t, db)
	handler = withAttemptSession(handler, cookie)
	challenge := createEvaluationChallenge(t, challengeStore)
	attempt := createCompletedAttemptHTTP(t, handler, challenge.ID, "escreva 0")
	if attempt.PassedCount != 0 || attempt.Review != nil {
		t.Fatalf("attempt=%+v", attempt)
	}

	missing := serve(t, handler, http.MethodGet, "/api/attempts/"+attempt.ID+"/review", "")
	if missing.Code != http.StatusNotFound || !strings.Contains(missing.Body.String(), "review_not_found") {
		t.Fatalf("missing status=%d body=%s", missing.Code, missing.Body.String())
	}
	comment := "  A solução precisa de explicação.\n世界  "
	body, _ := json.Marshal(map[string]string{"reviewerName": "  Ana  ", "comment": comment, "verdict": "approved"})
	createdResponse := serve(t, handler, http.MethodPut, "/api/attempts/"+attempt.ID+"/review", string(body))
	created := decodeReview(t, createdResponse.Body.Bytes())
	if createdResponse.Code != http.StatusCreated || createdResponse.Header().Get("Location") != "/api/attempts/"+attempt.ID+"/review" || created.ReviewerName != "Ana" || created.Comment != comment || created.Verdict != "approved" || created.CreatedAt != created.UpdatedAt {
		t.Fatalf("status=%d location=%q review=%+v", createdResponse.Code, createdResponse.Header().Get("Location"), created)
	}

	updatedBody := `{"reviewerName":"Bia","comment":"Revise o raciocínio.","verdict":"needs_revision"}`
	updatedResponse := serve(t, handler, http.MethodPut, "/api/attempts/"+attempt.ID+"/review", updatedBody)
	updated := decodeReview(t, updatedResponse.Body.Bytes())
	if updatedResponse.Code != http.StatusOK || updated.CreatedAt != created.CreatedAt || updated.ReviewerName != "Ana" || updated.Verdict != "needs_revision" {
		t.Fatalf("status=%d review=%+v", updatedResponse.Code, updated)
	}
	get := serve(t, handler, http.MethodGet, "/api/attempts/"+attempt.ID+"/review", "")
	if got := decodeReview(t, get.Body.Bytes()); get.Code != http.StatusOK || got != updated {
		t.Fatalf("status=%d got=%+v want=%+v", get.Code, got, updated)
	}
	full := decodeAttempt(t, serve(t, handler, http.MethodGet, "/api/attempts/"+attempt.ID, "").Body.String())
	if full.Review == nil || *full.Review != updated || full.PassedCount != attempt.PassedCount || full.TotalCount != attempt.TotalCount || len(full.Results) != len(attempt.Results) || full.Snapshot.Title != attempt.Snapshot.Title {
		t.Fatalf("full attempt changed=%+v", full)
	}
}

func TestReviewHTTPValidationRunningAndMissingAttempts(t *testing.T) {
	handler, db, challengeStore := newAttemptsHandler(t, filepath.Join(t.TempDir(), "caminho.db"))
	defer db.Close()
	account, cookie := attemptTestSession(t, db)
	handler = withAttemptSession(handler, cookie)
	challenge := createEvaluationChallenge(t, challengeStore)
	completed := createCompletedAttemptHTTP(t, handler, challenge.ID, "escreva 0")
	running, err := attempts.NewSQLite(db).Create(t.Context(), challenge.ID, "escreva 0", attempts.Author{UserID: account.ID, Name: account.Name})
	if err != nil {
		t.Fatal(err)
	}
	valid := `{"reviewerName":"Ana","comment":"Comentário","verdict":"approved"}`
	for _, test := range []struct {
		name, target, body, code string
		status                   int
	}{
		{"running", "/api/attempts/" + running.ID + "/review", valid, "attempt_not_finished", 409},
		{"missing attempt", "/api/attempts/missing/review", valid, "attempt_not_found", 404},
		{"invalid json", "/api/attempts/" + completed.ID + "/review", `{`, "invalid_json", 400},
		{"multiple json", "/api/attempts/" + completed.ID + "/review", valid + `{}`, "invalid_json", 400},
		{"unknown", "/api/attempts/" + completed.ID + "/review", `{"reviewerName":"Ana","comment":"C","verdict":"approved","attemptId":"x"}`, "invalid_json", 400},
		{"null comment", "/api/attempts/" + completed.ID + "/review", `{"reviewerName":"Ana","comment":null,"verdict":"approved"}`, "missing_comment", 400},
		{"blank comment", "/api/attempts/" + completed.ID + "/review", `{"reviewerName":"Ana","comment":" \n ","verdict":"approved"}`, "invalid_comment", 400},
		{"long comment", "/api/attempts/" + completed.ID + "/review", `{"reviewerName":"Ana","comment":"` + strings.Repeat("x", 8193) + `","verdict":"approved"}`, "comment_too_large", 413},
		{"null verdict", "/api/attempts/" + completed.ID + "/review", `{"reviewerName":"Ana","comment":"C","verdict":null}`, "missing_verdict", 400},
		{"invalid verdict", "/api/attempts/" + completed.ID + "/review", `{"reviewerName":"Ana","comment":"C","verdict":"rejected"}`, "invalid_verdict", 400},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := serve(t, handler, http.MethodPut, test.target, test.body)
			if response.Code != test.status || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}

	exactComment := strings.Repeat("á", 4096)
	body, _ := json.Marshal(map[string]string{"comment": exactComment, "verdict": "approved"})
	response := serve(t, handler, http.MethodPut, "/api/attempts/"+completed.ID+"/review", string(body))
	if response.Code != http.StatusCreated || decodeReview(t, response.Body.Bytes()).Comment != exactComment {
		t.Fatalf("exact limits status=%d body=%s", response.Code, response.Body.String())
	}

	large := `{"reviewerName":"Ana","comment":"` + strings.Repeat("x", httpapi.MaxReviewRequestBytes) + `","verdict":"approved"}`
	if response := serve(t, handler, http.MethodPut, "/api/attempts/"+completed.ID+"/review", large); response.Code != http.StatusRequestEntityTooLarge || !strings.Contains(response.Body.String(), "request_too_large") {
		t.Fatalf("large body status=%d body=%s", response.Code, response.Body.String())
	}
	request := httptest.NewRequest(http.MethodPut, "/api/attempts/"+completed.ID+"/review", bytes.NewReader([]byte{'{', '"', 'x', '"', ':', '"', 0xff, '"', '}'}))
	request.Header.Set("Content-Type", "application/json")
	invalidUTF8 := httptest.NewRecorder()
	handler.ServeHTTP(invalidUTF8, request)
	if invalidUTF8.Code != http.StatusBadRequest || !strings.Contains(invalidUTF8.Body.String(), "invalid_json") {
		t.Fatalf("utf8 status=%d body=%s", invalidUTF8.Code, invalidUTF8.Body.String())
	}
	unsupported := httptest.NewRequest(http.MethodPut, "/api/attempts/"+completed.ID+"/review", strings.NewReader(valid))
	unsupportedReview := httptest.NewRecorder()
	handler.ServeHTTP(unsupportedReview, unsupported)
	if unsupportedReview.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("unsupported status=%d body=%s", unsupportedReview.Code, unsupportedReview.Body.String())
	}
	if response := serve(t, handler, http.MethodDelete, "/api/attempts/"+completed.ID+"/review", ""); response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("method status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestReviewHTTPRealFlowPersistsAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caminho.db")
	handler, db, catalog := newAttemptsHandler(t, path)
	challenge := createEvaluationChallenge(t, catalog)
	_, cookie := attemptTestSession(t, db)
	server := httptest.NewServer(withAttemptSession(handler, cookie))
	attemptBody, _ := json.Marshal(map[string]string{"source": "escreva 0"})
	attemptResponse, err := http.Post(server.URL+"/api/challenges/"+challenge.ID+"/attempts", "application/json", bytes.NewReader(attemptBody))
	if err != nil {
		t.Fatal(err)
	}
	attemptJSON, _ := io.ReadAll(attemptResponse.Body)
	attemptResponse.Body.Close()
	attempt := decodeAttempt(t, string(attemptJSON))
	if attemptResponse.StatusCode != http.StatusCreated || attempt.PassedCount != 0 {
		t.Fatalf("attempt status=%d body=%s", attemptResponse.StatusCode, attemptJSON)
	}

	put := func(body string) (*http.Response, savedReview) {
		t.Helper()
		request, err := http.NewRequest(http.MethodPut, server.URL+"/api/attempts/"+attempt.ID+"/review", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := io.ReadAll(response.Body)
		response.Body.Close()
		return response, decodeReview(t, encoded)
	}
	createdResponse, created := put(`{"reviewerName":"Ana","comment":"Aprovado manualmente.","verdict":"approved"}`)
	if createdResponse.StatusCode != http.StatusCreated || created.Verdict != "approved" || attempt.PassedCount != 0 {
		t.Fatalf("status=%d review=%+v attempt=%+v", createdResponse.StatusCode, created, attempt)
	}
	updatedResponse, updated := put(`{"reviewerName":"Ana","comment":"Inclua uma explicação.","verdict":"needs_revision"}`)
	if updatedResponse.StatusCode != http.StatusOK || updated.CreatedAt != created.CreatedAt || updated.Verdict != "needs_revision" {
		t.Fatalf("status=%d updated=%+v", updatedResponse.StatusCode, updated)
	}
	server.Close()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	restartedHandler, restartedDB, _ := newAttemptsHandler(t, path)
	defer restartedDB.Close()
	restarted := httptest.NewServer(withAttemptSession(restartedHandler, cookie))
	defer restarted.Close()
	for _, path := range []string{"/api/attempts/" + attempt.ID + "/review", "/api/attempts/" + attempt.ID} {
		response, err := http.Get(restarted.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusOK || !bytes.Contains(encoded, []byte(`"verdict":"needs_revision"`)) {
			t.Fatalf("path=%s status=%d body=%s", path, response.StatusCode, encoded)
		}
	}
}

func TestReviewStoreFailuresDoNotLeakInternalDetails(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "caminho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := &failingAttemptStore{created: attempts.Attempt{ID: "id", State: attempts.StateCompleted}}
	_, cookie := attemptTestSession(t, db)
	handler := withAttemptSession(attemptHandlerWithIdentity(db, challenges.NewSQLite(db), store), cookie)
	for _, test := range []struct {
		method, body string
	}{
		{http.MethodGet, ""},
		{http.MethodPut, `{"reviewerName":"Ana","comment":"Comentário","verdict":"approved"}`},
	} {
		response := serve(t, handler, test.method, "/api/attempts/id/review", test.body)
		if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), "internal_error") || strings.Contains(response.Body.String(), "SQL") || strings.Contains(response.Body.String(), "/private") {
			t.Fatalf("method=%s status=%d body=%s", test.method, response.Code, response.Body.String())
		}
	}
}
