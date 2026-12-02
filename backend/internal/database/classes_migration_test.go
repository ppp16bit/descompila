package database

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"
)

func TestMigration007PreservesGlobalCatalogAndDoesNotGrantTeachingByProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "version6.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	previous := fstest.MapFS{}
	for _, name := range []string{
		"migrations/001_create_programs.sql", "migrations/002_create_challenges.sql",
		"migrations/003_create_attempts.sql", "migrations/004_add_attempt_reviews.sql",
		"migrations/005_create_users_and_sessions.sql", "migrations/006_add_authorship.sql",
	} {
		previous[name] = &fstest.MapFile{Data: mustReadMigration(t, name)}
	}
	if err := applyMigrations(t.Context(), old, previous); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO users VALUES ('u','Ana','ana','protected','professor','2026-01-01T00:00:00Z')`,
		`INSERT INTO user_sessions VALUES ('hash','u',1,2)`,
		`INSERT INTO challenges VALUES ('c','Título','Descrição','','active','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO challenge_test_cases VALUES ('c',0,'["5"]','10\n')`,
		`INSERT INTO attempts VALUES ('a','c','escreva 10','{"ID":"c","Title":"Título"}','completed','[]',1,1,'','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z','u','Ana')`,
		`INSERT INTO attempt_reviews VALUES ('a','Ana','Original','approved','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z','u')`,
	} {
		if _, err := old.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	read := func(db *sql.DB) []string {
		var values []string
		for _, query := range []string{
			`SELECT json_array(id,name,name_key,password_hash,profile_role,created_at) FROM users`,
			`SELECT json_array(token_hash,user_id,created_at,expires_at) FROM user_sessions`,
			`SELECT json_array(id,title,description,initial_source,status,created_at,updated_at) FROM challenges`,
			`SELECT json_array(challenge_id,position,inputs_json,expected_output) FROM challenge_test_cases`,
			`SELECT json_array(id,challenge_id,source,snapshot_json,state,results_json,passed_count,total_count,interruption_reason,created_at,completed_at,author_user_id,author_name) FROM attempts`,
			`SELECT json_array(attempt_id,reviewer_name,comment,verdict,created_at,updated_at,reviewer_user_id) FROM attempt_reviews`,
		} {
			var value string
			if err := db.QueryRow(query).Scan(&value); err != nil {
				t.Fatal(err)
			}
			values = append(values, value)
		}
		return values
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
		if after := read(db.SQL()); !reflect.DeepEqual(before, after) {
			t.Fatal("migration rewrote history", after)
		}
		var classID sql.NullString
		if err := db.SQL().QueryRow("SELECT class_id FROM challenges WHERE id='c'").Scan(&classID); err != nil || classID.Valid {
			t.Fatal("global challenge made private", err)
		}
		for _, table := range []string{"teaching_permissions", "classes", "class_members"} {
			var count int
			if err := db.SQL().QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 0 {
				t.Fatal("invented class or teaching grant", table, count, err)
			}
		}
		if _, err := db.SQL().Exec(`UPDATE challenges SET class_id='missing' WHERE id='c'`); err == nil {
			t.Fatal("missing class foreign key accepted")
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
