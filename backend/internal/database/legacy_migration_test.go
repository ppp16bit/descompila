package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigration015ArchivesLegacyDataAndPreservesChallengeVisibility(t *testing.T) {
	path := filepath.Join(t.TempDir(), "version14.db")
	old := openSQLiteAtMigration(t, path, 14)
	for _, statement := range []string{
		`INSERT INTO users VALUES ('u','Ana','ana','test-hash','professor','t')`,
		`INSERT INTO teaching_permissions VALUES ('u','t')`,
		`INSERT INTO classes VALUES ('c','Aula','u','active','code-hash','t','t')`,
		`INSERT INTO class_members VALUES ('c','u','t')`,
		`INSERT INTO challenges (id,title,description,initial_source,status,created_at,updated_at,class_id)
		 VALUES ('private','Desafio da turma','Descrição','','active','t','t','c'),
		        ('public','Desafio do catálogo','Descrição','','active','t','t',NULL)`,
		`INSERT INTO challenge_test_cases VALUES ('private',0,'["5"]','10',1)`,
		`INSERT INTO attempts (id,challenge_id,source,snapshot_json,state,results_json,passed_count,total_count,
		                        interruption_reason,created_at,completed_at,author_user_id,author_name)
		 VALUES ('a','private','escreva 10','{"Title":"Original"}','completed','[]',1,1,'','t','t','u','Ana')`,
		`INSERT INTO attempt_reviews VALUES ('a','Ana','Conferido','approved','t','t','u')`,
		`INSERT INTO room_records VALUES ('r','i','Sala','u','c','open','','t',NULL)`,
		`INSERT INTO room_executions (id,room_id,participant_id,participant_name,user_id,state,snapshot_json,created_at)
		 VALUES ('e','r','p','Ana','u','running','{"Source":"# original"}','t')`,
		`INSERT INTO room_execution_events VALUES ('e',0,'{"category":"output"}')`,
		`INSERT INTO room_messages VALUES ('m','r',1,'p','Ana','u','client-message-01','Olá','t')`,
	} {
		if _, err := old.ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	const challengeHistory = `SELECT json_array(c.title,c.status,tc.inputs_json,tc.expected_output,tc.hidden,
		a.source,a.snapshot_json,a.state,a.author_user_id,r.comment,r.verdict,r.reviewer_user_id)
		FROM challenges c JOIN challenge_test_cases tc ON tc.challenge_id=c.id
		JOIN attempts a ON a.challenge_id=c.id JOIN attempt_reviews r ON r.attempt_id=a.id WHERE c.id='private'`
	read := func(t *testing.T, db *sql.DB, query string) string {
		t.Helper()
		var value string
		if err := db.QueryRowContext(t.Context(), query).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := read(t, old, challengeHistory)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	for _, phase := range []string{"upgrade", "reopen"} {
		t.Run(phase, func(t *testing.T) {
			db, err := OpenSQLite(t.Context(), path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			for _, check := range []struct{ query, want string }{
				{challengeHistory, before},
				{`SELECT catalog_visible FROM challenges WHERE id='private'`, "0"},
				{`SELECT catalog_visible FROM challenges WHERE id='public'`, "1"},
				{`SELECT count(*) FROM pragma_table_info('challenges') WHERE name='class_id'`, "0"},
				{`SELECT count(*) FROM pragma_foreign_key_check`, "0"},
				{`SELECT count(*) FROM legacy_records`, "8"},
				{`SELECT count(*) FROM sqlite_schema WHERE type='table' AND name IN
				  (SELECT source_table FROM legacy_records WHERE source_table<>'challenges')`, "0"},
				{`SELECT json_extract(payload_json,'$.user_id') FROM legacy_records WHERE source_table='teaching_permissions'`, "u"},
				{`SELECT json_extract(payload_json,'$.access_code_hash') FROM legacy_records WHERE source_table='classes'`, "code-hash"},
				{`SELECT json_extract(payload_json,'$.class_id') FROM legacy_records WHERE source_table='class_members'`, "c"},
				{`SELECT json_type(payload_json,'$.closed_at') FROM legacy_records WHERE source_table='room_records'`, "null"},
				{`SELECT json_extract(payload_json,'$.snapshot_json') FROM legacy_records WHERE source_table='room_executions'`, `{"Source":"# original"}`},
				{`SELECT json_extract(payload_json,'$.payload_json') FROM legacy_records WHERE source_table='room_execution_events'`, `{"category":"output"}`},
				{`SELECT json_extract(payload_json,'$.text') FROM legacy_records WHERE source_table='room_messages'`, "Olá"},
				{`SELECT payload_json FROM legacy_records WHERE source_table='challenges'`, `{"id":"private","class_id":"c"}`},
			} {
				if got := read(t, db.SQL(), check.query); got != check.want {
					t.Errorf("%s: got %q, want %q", check.query, got, check.want)
				}
			}
		})
	}
}
