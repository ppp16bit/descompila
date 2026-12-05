package httpapi

import (
	"path/filepath"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/identity"
)

func TestLegacyClassResourcesStayPrivate(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "legacy.db"))
	_, client := h.account(t, "Ana", identity.RoleTeacher)
	public, private := h.challenge(t), h.challenge(t)
	completed := submitForProgress(t, h, client, private.ID, "escreva 10")
	attemptPath := "/api/attempts/" + completed.ID
	review := map[string]string{"comment": "Parecer privado", "verdict": "approved"}
	if _, err := h.db.SQL().ExecContext(t.Context(), `INSERT INTO attempt_reviews
		(attempt_id, reviewer_name, comment, verdict, created_at, updated_at)
		VALUES (?, 'Ana', 'Parecer privado', 'approved', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, completed.ID); err != nil {
		t.Fatal(err)
	}
	store := attempts.NewSQLite(h.db)
	active, err := store.Create(t.Context(), private.ID, "escreva 10")
	if err != nil {
		t.Fatal(err)
	}

	// Exercise the catalog boundary on the retired records after migration.
	const classID, roomID = "legacy-class", "legacy-room"
	if _, err := h.db.SQL().ExecContext(t.Context(), `UPDATE challenges SET catalog_visible=0 WHERE id=?`, private.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.SQL().ExecContext(t.Context(), `INSERT INTO legacy_records (source_table,payload_json) VALUES
		('room_records',json_object('id',?,'class_id',?,'state','open')),
		('room_executions',json_object('id','legacy-run','room_id',?,'state','running')),
		('room_messages',json_object('id','legacy-message','room_id',?,'text','Mensagem privada'))`,
		roomID, classID, roomID, roomID); err != nil {
		t.Fatal(err)
	}

	h.call(t, client, "GET", "/api/classes", "", nil, 404)
	h.call(t, client, "POST", "/api/classes/join", "", map[string]string{"accessCode": "ANTIGO"}, 404)
	h.call(t, client, "GET", "/api/classes/"+classID+"/progress", "", nil, 404)
	h.call(t, client, "POST", "/api/rooms", "", map[string]string{"classId": classID}, 400)

	catalog := decodeAuthorship[challengeListDTO](t, h.call(t, client, "GET", "/api/challenges", "", nil, 200))
	if len(catalog.Items) != 1 || catalog.Items[0].ID != public.ID {
		t.Fatal("private challenge in catalog", catalog)
	}
	personal := decodeAuthorship[progressDTO](t, h.call(t, client, "GET", "/api/me/progress", "", nil, 200))
	if personal.Summary.ChallengeCount != 1 || personal.Summary.SolvedChallengeCount != 0 {
		t.Fatal("private challenge or attempt in progress", personal)
	}
	challengePath := "/api/challenges/" + private.ID
	h.call(t, client, "GET", challengePath, "", nil, 404)
	h.call(t, client, "PATCH", challengePath+"/status", "", map[string]string{"status": "archived"}, 404)
	h.call(t, client, "GET", challengePath+"/attempts", "", nil, 404)
	h.call(t, client, "POST", challengePath+"/attempts", "", map[string]string{"source": "escreva 10"}, 404)
	h.call(t, client, "GET", attemptPath, "", nil, 404)
	h.call(t, client, "GET", attemptPath+"/review", "", nil, 404)
	h.call(t, client, "PUT", attemptPath+"/review", "", review, 404)

	h.call(t, client, "GET", "/api/rooms/owned", "", nil, 404)
	roomPath := "/api/rooms/" + roomID
	for _, path := range []string{"/history", "/executions/legacy-run", "/messages"} {
		h.call(t, client, "GET", roomPath+path, "", nil, 404)
	}
	h.call(t, client, "POST", roomPath+"/close", "", nil, 404)

	if n, err := store.InterruptRunning(t.Context(), "server_restarted"); err != nil || n != 0 {
		t.Fatal("private attempt entered recovery", n, err)
	}
	var attemptState, roomState, executionState string
	if err := h.db.SQL().QueryRowContext(t.Context(), `SELECT
		(SELECT state FROM attempts WHERE id=?),
		(SELECT json_extract(payload_json,'$.state') FROM legacy_records
		 WHERE source_table='room_records' AND json_extract(payload_json,'$.id')=?),
		(SELECT json_extract(payload_json,'$.state') FROM legacy_records
		 WHERE source_table='room_executions' AND json_extract(payload_json,'$.id')='legacy-run')`, active.ID, roomID).
		Scan(&attemptState, &roomState, &executionState); err != nil {
		t.Fatal(err)
	}
	if attemptState != "running" || roomState != "open" || executionState != "running" {
		t.Fatal("recovery changed private records", attemptState, roomState, executionState)
	}
}
