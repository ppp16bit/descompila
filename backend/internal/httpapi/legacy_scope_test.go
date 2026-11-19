package httpapi

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/attempts"
	"github.com/ppp16bit/tcc-project/backend/internal/identity"
	"github.com/ppp16bit/tcc-project/backend/internal/progress"
	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
)

func TestLegacyClassResourcesStayPrivate(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "legacy.db"))
	owner, client := h.account(t, "Ana", identity.RoleTeacher)
	public, private := h.challenge(t), h.challenge(t)
	completed := submitForProgress(t, h, client, private.ID, "exiba 10")
	attemptPath := "/api/attempts/" + completed.ID
	review := map[string]string{"comment": "Parecer privado", "verdict": "approved"}
	h.call(t, client, "PUT", attemptPath+"/review", "", review, 201)
	store := attempts.NewSQLite(h.db)
	active, err := store.Create(t.Context(), private, "exiba 10")
	if err != nil {
		t.Fatal(err)
	}

	// Reproduce persisted data from before removal, without enabling class routes.
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := h.db.SQL().ExecContext(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	const classID, roomID = "legacy-class", "legacy-room"
	now := time.Now().UTC().Format(time.RFC3339Nano)
	exec(`INSERT INTO classes (id,name,owner_user_id,status,access_code_hash,created_at,updated_at)
		VALUES (?,'Privada',?,'active','hash',?,?)`, classID, owner.ID, now, now)
	exec(`UPDATE challenges SET class_id=? WHERE id=?`, classID, private.ID)
	exec(`INSERT INTO room_records (id,instance_id,title,owner_user_id,class_id,state,created_at)
		VALUES (?,'legacy-instance','Sala privada',?,?,'open',?)`, roomID, owner.ID, classID, now)
	exec(`INSERT INTO room_executions (id,room_id,participant_id,participant_name,user_id,state,snapshot_json,created_at)
		VALUES ('legacy-run',?,'legacy-participant','Ana',?,'running','{}',?)`, roomID, owner.ID, now)
	exec(`INSERT INTO room_messages (id,room_id,sequence,participant_id,participant_name,user_id,client_message_id,text,created_at)
		VALUES ('legacy-message',?,1,'legacy-participant','Ana',?,'legacy-message-01','Mensagem privada',?)`, roomID, owner.ID, now)

	h.call(t, client, "GET", "/api/classes", "", nil, 404)
	h.call(t, client, "POST", "/api/classes/join", "", map[string]string{"accessCode": "ANTIGO"}, 404)
	h.call(t, client, "GET", "/api/classes/"+classID+"/progress", "", nil, 404)
	h.call(t, client, "POST", "/api/rooms", "", map[string]string{"classId": classID}, 400)

	catalog := decodeAuthorship[challengeListDTO](t, h.call(t, client, "GET", "/api/challenges", "", nil, 200))
	if len(catalog.Items) != 1 || catalog.Items[0].ID != public.ID {
		t.Fatal("private challenge in catalog", catalog)
	}
	page := decodeAuthorship[progress.PersonalPage](t, h.call(t, client, "GET", "/api/me/progress", "", nil, 200))
	if len(page.Items) != 1 || page.Items[0].ID != public.ID || page.Summary.ChallengeCount != 1 || page.Summary.Counts.AttemptCount != 0 {
		t.Fatal("private challenge or attempt in progress", page)
	}
	challengePath := "/api/challenges/" + private.ID
	h.call(t, client, "GET", challengePath, "", nil, 404)
	h.call(t, client, "PATCH", challengePath+"/status", "", map[string]string{"status": "archived"}, 404)
	h.call(t, client, "GET", challengePath+"/attempts", "", nil, 404)
	h.call(t, client, "GET", attemptPath, "", nil, 404)
	h.call(t, client, "GET", attemptPath+"/review", "", nil, 404)
	h.call(t, client, "PUT", attemptPath+"/review", "", review, 404)

	owned := decodeAuthorship[struct{ Items []roomRecordDTO }](t, h.call(t, client, "GET", "/api/rooms/owned", "", nil, 200))
	if len(owned.Items) != 0 {
		t.Fatal("private room in history", owned.Items)
	}
	roomPath := "/api/rooms/" + roomID
	for _, path := range []string{"/history", "/executions/legacy-run", "/messages"} {
		h.call(t, client, "GET", roomPath+path, "", nil, 404)
	}
	h.call(t, client, "POST", roomPath+"/close", "", nil, 404)

	if n, err := store.InterruptRunning(t.Context(), "server_restarted"); err != nil || n != 0 {
		t.Fatal("private attempt entered recovery", n, err)
	}
	if err := rooms.NewSQLite(h.db).Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	var attemptState, roomState, executionState string
	if err := h.db.SQL().QueryRowContext(t.Context(), `SELECT a.state,r.state,e.state
		FROM attempts a, room_records r JOIN room_executions e ON e.room_id=r.id WHERE a.id=? AND r.id=?`, active.ID, roomID).
		Scan(&attemptState, &roomState, &executionState); err != nil {
		t.Fatal(err)
	}
	if attemptState != "running" || roomState != "open" || executionState != "running" {
		t.Fatal("recovery changed private records", attemptState, roomState, executionState)
	}
}
