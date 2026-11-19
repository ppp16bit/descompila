package database

import (
	"database/sql"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestMigration008PreservesClassScopesAndCreatesNoInventedRoomHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "version7.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	previous := fstest.MapFS{}
	for _, name := range []string{
		"migrations/001_create_programs.sql", "migrations/002_create_challenges.sql", "migrations/003_create_attempts.sql",
		"migrations/004_add_attempt_reviews.sql", "migrations/005_create_users_and_sessions.sql", "migrations/006_add_authorship.sql", "migrations/007_create_classes.sql",
	} {
		previous[name] = &fstest.MapFile{Data: mustReadMigration(t, name)}
	}
	if err := applyMigrations(t.Context(), old, previous); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO users VALUES ('u','Ana','ana','protected','professor','2026-01-01T00:00:00Z')`,
		`INSERT INTO teaching_permissions VALUES ('u','2026-01-01T00:00:00Z')`,
		`INSERT INTO classes VALUES ('c','Aula','u','active','hashed','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO challenges (id,title,description,initial_source,status,created_at,updated_at,class_id) VALUES ('q','Privado','Original','','active','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z','c')`,
	} {
		if _, err := old.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()
	for i := 0; i < 2; i++ {
		db, err := OpenSQLite(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		var title, owner, classID, description string
		if err := db.SQL().QueryRow(`SELECT c.name,c.owner_user_id,q.class_id,q.description FROM classes c JOIN challenges q ON q.class_id=c.id`).Scan(&title, &owner, &classID, &description); err != nil || title != "Aula" || owner != "u" || classID != "c" || description != "Original" {
			t.Fatal(title, owner, classID, description, err)
		}
		for _, table := range []string{"room_records", "room_executions", "room_execution_events"} {
			var count int
			if err := db.SQL().QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 0 {
				t.Fatal("migration invented history", table, count, err)
			}
		}
		if _, err := db.SQL().Exec(`INSERT INTO room_records (id,instance_id,title,owner_user_id,state,created_at) VALUES ('r','i','','missing','open','t')`); err == nil {
			t.Fatal("missing owner FK accepted")
		}
		if _, err := db.SQL().Exec(`INSERT INTO room_records (id,instance_id,title,class_id,state,created_at) VALUES ('r','i','','c','open','t')`); err == nil {
			t.Fatal("class room without owner accepted")
		}
		db.Close()
	}
}
