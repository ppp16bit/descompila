package database

import (
	"database/sql"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"

	_ "modernc.org/sqlite"
)

func TestMigration004RealConnectionPreservesData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.db")
	old, err := sql.Open("sqlite", path+"?_pragma=foreign_keys%28ON%29&_pragma=busy_timeout%285000%29")
	if err != nil {
		t.Fatal(err)
	}
	old.SetMaxOpenConns(1)
	previous := fstest.MapFS{}
	for _, name := range []string{"migrations/001_create_programs.sql", "migrations/002_create_challenges.sql", "migrations/003_create_attempts.sql"} {
		previous[name] = &fstest.MapFile{Data: mustReadMigration(t, name)}
	}
	if err := applyMigrations(t.Context(), old, previous); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO programs VALUES ('p','Nome',' código ','["", "á"]','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO challenges VALUES ('c','Somando dois números','Descrição','var x =','active','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO challenge_test_cases VALUES ('c',0,'["á", ""]','10\n')`,
		`INSERT INTO attempts VALUES ('a','c','escreva 10','{"title":"Título","cases":["á"]}','completed','[{"status":"passed","output":"10\\n"}]',1,1,'','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
	} {
		if _, err := old.ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	read := func(db *sql.DB) []string {
		var values []string
		for _, q := range []string{
			`SELECT json_array(id,name,source,inputs_json,created_at,updated_at) FROM programs`,
			`SELECT json_array(id,title,description,initial_source,status,created_at,updated_at) FROM challenges`,
			`SELECT json_array(challenge_id,position,inputs_json,expected_output) FROM challenge_test_cases`,
			`SELECT json_array(id,challenge_id,source,snapshot_json,state,results_json,passed_count,total_count,interruption_reason,created_at,completed_at) FROM attempts`,
		} {
			var value string
			if err := db.QueryRowContext(t.Context(), q).Scan(&value); err != nil {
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
	db, err := OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if after := read(db.SQL()); !reflect.DeepEqual(before, after) {
		t.Fatalf("before=%v after=%v", before, after)
	}
	var difficulty string
	if err := db.SQL().QueryRow("SELECT difficulty FROM challenges WHERE id = 'c'").Scan(&difficulty); err != nil || difficulty != "easy" {
		t.Fatalf("migrated difficulty=%q err=%v", difficulty, err)
	}
	var position int
	if err := db.SQL().QueryRow(`SELECT template.position FROM challenges c
        JOIN challenge_catalog_templates template ON template.key = c.catalog_key WHERE c.id = 'c'`).Scan(&position); err != nil || position != 2 {
		t.Fatalf("catalog position=%d err=%v", position, err)
	}
	var enabled, indexCount, versionCount int
	if err := db.SQL().QueryRow("PRAGMA foreign_keys").Scan(&enabled); err != nil || enabled != 1 {
		t.Fatalf("foreign_keys=%d err=%v", enabled, err)
	}
	if err := db.SQL().QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='index' AND name='attempts_challenge_created_at_id_idx'`).Scan(&indexCount); err != nil || indexCount != 1 {
		t.Fatalf("index=%d err=%v", indexCount, err)
	}
	rows, err := db.SQL().Query("PRAGMA foreign_key_check")
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		t.Fatal("foreign key violation")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if _, err := db.SQL().Exec(`INSERT INTO attempt_reviews (attempt_id,reviewer_name,comment,verdict,created_at,updated_at) VALUES ('missing','Ana','x','approved','t','t')`); err == nil {
		t.Fatal("missing foreign key accepted")
	}
	if _, err := db.SQL().Exec(`UPDATE attempts SET state='invalid' WHERE id='a'`); err == nil {
		t.Fatal("invalid state accepted")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.SQL().QueryRow("SELECT count(*) FROM schema_migrations").Scan(&versionCount); err != nil || versionCount != 15 {
		t.Fatalf("versions=%d err=%v", versionCount, err)
	}
	if after := read(db.SQL()); !reflect.DeepEqual(before, after) {
		t.Fatalf("reopen changed data: %v", after)
	}
}

func TestMigrationSQLFailureRollsBack(t *testing.T) {
	db, err := sql.Open("sqlite", t.TempDir()+"/failure.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	files := fstest.MapFS{
		"migrations/001_first.sql":   {Data: []byte("CREATE TABLE first_table (id TEXT);")},
		"migrations/002_invalid.sql": {Data: []byte("CREATE TABL invalid SQL;")},
	}
	if err := applyMigrations(t.Context(), db, files); err == nil {
		t.Fatal("expected SQL migration failure")
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name IN ('first_table','schema_migrations')").Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial migration: %d %v", count, err)
	}
}

func TestMigrationAddsChallengesWithoutChangingPrograms(t *testing.T) {
	db, err := sql.Open("sqlite", t.TempDir()+"/existing.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	first := fstest.MapFS{"migrations/001_create_programs.sql": {Data: mustReadMigration(t, "migrations/001_create_programs.sql")}}
	if err := applyMigrations(t.Context(), db, first); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO programs (id,name,source,inputs_json,created_at,updated_at)
        VALUES ('kept','Programa','escreva 1','[]','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := applyMigrations(t.Context(), db, migrationFiles); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := db.QueryRow("SELECT name FROM programs WHERE id = 'kept'").Scan(&name); err != nil || name != "Programa" {
		t.Fatalf("program was not preserved: name=%q err=%v", name, err)
	}
	var migrations int
	if err := db.QueryRow("SELECT count(*) FROM schema_migrations").Scan(&migrations); err != nil || migrations != 15 {
		t.Fatalf("migration count=%d err=%v", migrations, err)
	}
}

func TestReviewMigrationPreservesExistingAttempts(t *testing.T) {
	db, err := sql.Open("sqlite", t.TempDir()+"/attempts.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	previous := fstest.MapFS{}
	for _, name := range []string{
		"migrations/001_create_programs.sql",
		"migrations/002_create_challenges.sql",
		"migrations/003_create_attempts.sql",
	} {
		previous[name] = &fstest.MapFile{Data: mustReadMigration(t, name)}
	}
	if err := applyMigrations(t.Context(), db, previous); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO challenges
        (id,title,description,initial_source,status,created_at,updated_at)
        VALUES ('challenge','T','D','','active','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO attempts
        (id,challenge_id,source,snapshot_json,state,results_json,passed_count,total_count,
         interruption_reason,created_at,completed_at)
        VALUES ('attempt','challenge','escreva 1','{}','completed','[]',0,0,'',
                '2026-01-01T00:00:00Z','2026-01-01T00:00:01Z')`); err != nil {
		t.Fatal(err)
	}
	if err := applyMigrations(t.Context(), db, migrationFiles); err != nil {
		t.Fatal(err)
	}
	var source string
	if err := db.QueryRow("SELECT source FROM attempts WHERE id = 'attempt'").Scan(&source); err != nil || source != "escreva 1" {
		t.Fatalf("source=%q err=%v", source, err)
	}
	if _, err := db.Exec("UPDATE attempts SET state = 'failed' WHERE id = 'attempt'"); err != nil {
		t.Fatalf("failed state was not added: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO attempt_reviews
        (attempt_id,reviewer_name,comment,verdict,created_at,updated_at)
        VALUES ('attempt','Ana','Comentário','approved','2026-01-01T00:00:02Z','2026-01-01T00:00:02Z')`); err != nil {
		t.Fatalf("review table unavailable: %v", err)
	}
}

func openSQLiteAtMigration(t *testing.T, path string, version int) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys%28ON%29")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{}
	next := fmt.Sprintf("migrations/%03d_", version+1)
	for _, name := range names {
		if name < next {
			files[name] = &fstest.MapFile{Data: mustReadMigration(t, name)}
		}
	}
	if err := applyMigrations(t.Context(), db, files); err != nil {
		t.Fatal(err)
	}
	return db
}

func mustReadMigration(t *testing.T, name string) []byte {
	t.Helper()
	contents, err := migrationFiles.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return contents
}
