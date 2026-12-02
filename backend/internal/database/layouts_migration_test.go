package database

import (
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestMigration010PreservesAttributedHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "version9.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	names, err := fs.Glob(migrationFiles, "migrations/00?_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	previous := fstest.MapFS{}
	for _, name := range names {
		previous[name] = &fstest.MapFile{Data: mustReadMigration(t, name)}
	}
	if err := applyMigrations(t.Context(), old, previous); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO users VALUES ('u','Ana','ana','protected','aluno','2026-01-01T00:00:00Z')`,
		`INSERT INTO challenges (id,title,description,initial_source,status,created_at,updated_at)
          VALUES ('c','Desafio','Descrição','','active','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`,
		`INSERT INTO attempts (id,challenge_id,source,snapshot_json,state,results_json,passed_count,total_count,
                interruption_reason,created_at,completed_at,author_user_id,author_name)
          VALUES ('a','c','escreva 10','{"Title":"Versão original"}','completed','[{"status":"passed"}]',1,1,'',
                '2026-01-01T00:00:00Z','2026-01-02T00:00:00Z','u','Ana')`,
		`INSERT INTO attempt_reviews (attempt_id,reviewer_name,comment,verdict,created_at,updated_at)
          VALUES ('a','Professor','Conferido','needs_revision','2026-01-02T00:00:00Z','2026-01-02T00:00:00Z')`,
	} {
		if _, err := old.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	read := func(db *sql.DB) string {
		t.Helper()
		var value string
		if err := db.QueryRow(`SELECT json_array(a.author_user_id,a.author_name,a.snapshot_json,a.results_json,
                a.state,a.passed_count,a.total_count,r.verdict,r.reviewer_user_id)
            FROM attempts a JOIN attempt_reviews r ON r.attempt_id = a.id`).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := read(old)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if after := read(db.SQL()); after != before {
		t.Fatal("migration rewrote attempt or review", before, after)
	}
	var count int
	if err := db.SQL().QueryRow("SELECT count(*) FROM workspace_layouts").Scan(&count); err != nil || count != 0 {
		t.Fatal("the migration should start with no saved layouts", count, err)
	}
	for _, statement := range []string{
		`INSERT INTO workspace_layouts VALUES ('missing','free','{}','2026-01-02T00:00:00Z')`,
		`INSERT INTO workspace_layouts VALUES ('u','unknown','{}','2026-01-02T00:00:00Z')`,
	} {
		if _, err := db.SQL().Exec(statement); err == nil {
			t.Fatal("invalid workspace scope accepted", statement)
		}
	}
}
