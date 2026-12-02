package database

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"
)

func TestMigration006PreservesHistoryWithoutInventingAuthors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "version5.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	previous := fstest.MapFS{}
	for _, name := range []string{
		"migrations/001_create_programs.sql", "migrations/002_create_challenges.sql",
		"migrations/003_create_attempts.sql", "migrations/004_add_attempt_reviews.sql",
		"migrations/005_create_users_and_sessions.sql",
	} {
		previous[name] = &fstest.MapFile{Data: mustReadMigration(t, name)}
	}
	if err := applyMigrations(t.Context(), old, previous); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO users VALUES ('u','Ana','ana','credential','aluno','2026-01-01T00:00:00Z')`,
		`INSERT INTO user_sessions VALUES ('session-hash','u',1,2)`,
		`INSERT INTO programs VALUES ('p','Programa',' código ','["á", ""]','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO challenges VALUES ('c','Título','Descrição','','active','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO challenge_test_cases VALUES ('c',0,'["5"]','10\n')`,
		`INSERT INTO attempts VALUES ('a','c','escreva 10','{"title":"Título"}','completed','[]',1,1,'','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO attempt_reviews VALUES ('a','Ana','Comentário antigo','approved','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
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
			t.Fatal("migration changed legacy data", after)
		}
		var authorID, authorName, reviewerID sql.NullString
		if err := db.SQL().QueryRow("SELECT author_user_id,author_name FROM attempts WHERE id='a'").Scan(&authorID, &authorName); err != nil || authorID.Valid || authorName.Valid {
			t.Fatal("invented attempt author", err)
		}
		if err := db.SQL().QueryRow("SELECT reviewer_user_id FROM attempt_reviews WHERE attempt_id='a'").Scan(&reviewerID); err != nil || reviewerID.Valid {
			t.Fatal("matching display name claimed old review", err)
		}
		for _, statement := range []string{
			`UPDATE attempts SET author_user_id='missing',author_name='Someone' WHERE id='a'`,
			`UPDATE attempts SET author_user_id='u' WHERE id='a'`,
			`UPDATE attempts SET author_name='Ana' WHERE id='a'`,
			`UPDATE attempt_reviews SET reviewer_user_id='missing' WHERE attempt_id='a'`,
		} {
			if _, err := db.SQL().Exec(statement); err == nil {
				t.Fatal("invalid author accepted", statement)
			}
		}
		var count int
		if err := db.SQL().QueryRow("SELECT count(*) FROM schema_migrations").Scan(&count); err != nil || count != 14 {
			t.Fatal(count, err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
