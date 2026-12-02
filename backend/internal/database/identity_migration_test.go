package database

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"
)

func TestMigration005PreservesLegacyDataAndAddsOnlyEmptyIdentityTables(t *testing.T) {
	path := filepath.Join(t.TempDir(), "version4.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	previous := fstest.MapFS{}
	for _, name := range []string{
		"migrations/001_create_programs.sql", "migrations/002_create_challenges.sql",
		"migrations/003_create_attempts.sql", "migrations/004_add_attempt_reviews.sql",
	} {
		previous[name] = &fstest.MapFile{Data: mustReadMigration(t, name)}
	}
	if err := applyMigrations(t.Context(), old, previous); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO programs VALUES ('p','Programa',' código ','["á", ""]','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO challenges VALUES ('c','Título','Descrição','','active','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO challenge_test_cases VALUES ('c',0,'["5"]','10\n')`,
		`INSERT INTO attempts VALUES ('a','c','escreva 10','{"title":"Título"}','completed','[]',1,1,'','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO attempt_reviews VALUES ('a','Ana','Original','approved','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
	} {
		if _, err := old.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	read := func(db *sql.DB) []string {
		var result []string
		for _, query := range []string{
			`SELECT json_array(id,name,source,inputs_json,created_at,updated_at) FROM programs`,
			`SELECT json_array(id,title,description,initial_source,status,created_at,updated_at) FROM challenges`,
			`SELECT json_array(challenge_id,position,inputs_json,expected_output) FROM challenge_test_cases`,
			`SELECT json_array(id,challenge_id,source,snapshot_json,state,results_json,passed_count,total_count,interruption_reason,created_at,completed_at) FROM attempts`,
			`SELECT json_array(attempt_id,reviewer_name,comment,verdict,created_at,updated_at) FROM attempt_reviews`,
		} {
			var value string
			if err := db.QueryRow(query).Scan(&value); err != nil {
				t.Fatal(err)
			}
			result = append(result, value)
		}
		return result
	}
	before := read(old)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		db, err := OpenSQLite(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if got := read(db.SQL()); !reflect.DeepEqual(before, got) {
			t.Fatal("migration changed legacy data", got)
		}
		for _, table := range []string{"users", "user_sessions"} {
			var count int
			if err := db.SQL().QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 0 {
				t.Fatal(table, count, err)
			}
		}
		if _, err := db.SQL().Exec(`INSERT INTO user_sessions VALUES ('hash','missing',1,2)`); err == nil {
			t.Fatal("missing user was accepted")
		}
		if _, err := db.SQL().Exec(`INSERT INTO users VALUES ('u','Ana','ana','hash','admin','2026-01-01T00:00:00Z')`); err == nil {
			t.Fatal("unrecognized role was accepted")
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
