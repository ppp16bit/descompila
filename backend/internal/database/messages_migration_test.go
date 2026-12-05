package database

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMigration009PreservesRoomExecutionHistoryWithoutInventingMessages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "version8.db")
	old := openSQLiteAtMigration(t, path, 8)
	for _, statement := range []string{
		`INSERT INTO room_records (id,instance_id,title,state,reason,created_at,closed_at) VALUES ('r','instance','Aula','closed','owner_closed','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO room_executions (id,room_id,participant_id,participant_name,state,snapshot_json,result_json,created_at,finished_at) VALUES ('e','r','p','Ana','finished','{"Source":"# original á","Inputs":["5"]}','{"version":1,"output":"10\n"}','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`,
		`INSERT INTO room_execution_events VALUES ('e',0,'{"category":"output","data":{"text":"10"}}')`,
	} {
		if _, err := old.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	readHistory := func(db *sql.DB) []string {
		var history []string
		for _, query := range []string{
			`SELECT json_array(id,instance_id,title,owner_user_id,class_id,state,reason,created_at,closed_at) FROM room_records`,
			`SELECT json_array(id,room_id,participant_id,participant_name,user_id,state,snapshot_json,result_json,cancellation_reason,created_at,finished_at) FROM room_executions`,
			`SELECT json_array(execution_id,position,payload_json) FROM room_execution_events`,
		} {
			var row string
			if err := db.QueryRow(query).Scan(&row); err != nil {
				t.Fatal(err)
			}
			history = append(history, row)
		}
		return history
	}
	before := readHistory(old)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		db := openSQLiteAtMigration(t, path, 9)
		if after := readHistory(db); !reflect.DeepEqual(before, after) {
			t.Fatal("migration rewrote execution history", before, after)
		}
		var count int
		if err := db.QueryRow("SELECT count(*) FROM room_messages").Scan(&count); err != nil || count != i {
			t.Fatal("invented message or lost existing record", count, err)
		}
		if i == 0 {
			if _, err := db.Exec(`INSERT INTO room_messages VALUES ('m','r',1,'p','Ana',NULL,'client-message-01','Olá','2026-01-02T00:00:00Z')`); err != nil {
				t.Fatal(err)
			}
			for _, statement := range []string{
				`INSERT INTO room_messages VALUES ('bad','missing',1,'p','Ana',NULL,'client-message-01','Texto','t')`,
				`INSERT INTO room_messages VALUES ('bad','r',2,'p','Ana','missing','client-message-02','Texto','t')`,
				`INSERT INTO room_messages VALUES ('bad','r',0,'p','Ana',NULL,'client-message-02','Texto','t')`,
				`INSERT INTO room_messages VALUES ('bad','r',2,'p','Ana',NULL,'client-message-01','Texto','t')`,
				`INSERT INTO room_messages VALUES ('bad','r',1,'other','Bia',NULL,'client-message-02','Texto','t')`,
				`INSERT INTO room_messages VALUES ('bad','r',2,'p','Ana',NULL,'client-message-02','','t')`,
			} {
				if _, err := db.Exec(statement); err == nil {
					t.Fatal("message storage invariant not enforced", statement)
				}
			}
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
