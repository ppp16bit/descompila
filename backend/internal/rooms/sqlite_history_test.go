package rooms

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	caminho "github.com/ppp16bit/tcc-project"
	"github.com/ppp16bit/tcc-project/backend/internal/database"
	"github.com/ppp16bit/tcc-project/backend/internal/execution"
)

func TestRoomSQLiteResultAndEventsCommitAtomicallyAndSurviveReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	db, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	store := NewSQLite(db)
	at := time.Now().UTC()
	r := Record{ID: "room", InstanceID: "instance", CreatedAt: at}
	if err := store.CreateRoom(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	run := RoomExecution{Status: ExecutionStatus{ID: "execution", ParticipantID: "p", ParticipantName: "Ana", CreatedAt: at},
		Snapshot: ExecutionSnapshot{Source: "# original á\n", Inputs: []string{"", " espaços \n"}, InputsRevision: 2}}
	if err := store.CreateExecution(t.Context(), r.ID, run); err != nil {
		t.Fatal(err)
	}
	other := run
	other.Status.ID = "other"
	if err := store.CreateExecution(t.Context(), r.ID, other); err == nil {
		t.Fatal("two running records admitted")
	}
	if _, err := db.SQL().Exec(`CREATE TRIGGER fail_event BEFORE INSERT ON room_execution_events WHEN new.position=1 BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	finished := at.Add(time.Second)
	run.Status.State, run.Status.FinishedAt = "finished", &finished
	run.Result = &execution.Result{Output: " parcial\n", Events: []any{"primeiro", "segundo", "terceiro"},
		Language: caminho.ExecutionResult{Started: true, RuntimeDiagnostics: []caminho.Diagnostic{{Line: 3, Column: 4, Message: "Erro real"}}}}
	if err := store.FinishExecution(t.Context(), r.ID, run); err == nil {
		t.Fatal("event failure committed result")
	}
	pending, err := store.GetExecution(t.Context(), r.ID, run.Status.ID)
	if err != nil || pending.Status.State != "running" || pending.Result != nil {
		t.Fatal(pending, err)
	}
	var count int
	if err := db.SQL().QueryRow("SELECT count(*) FROM room_execution_events").Scan(&count); err != nil || count != 0 {
		t.Fatal("partial event transaction", count, err)
	}
	if _, err := db.SQL().Exec("DROP TRIGGER fail_event"); err != nil {
		t.Fatal(err)
	}
	if err := store.FinishExecution(t.Context(), r.ID, run); err != nil {
		t.Fatal(err)
	}
	if err := store.FinishExecution(t.Context(), r.ID, run); !errors.Is(err, ErrExecutionNotFound) {
		t.Fatal("terminal result overwritten", err)
	}
	if _, err := store.GetExecution(t.Context(), "other-room", run.Status.ID); !errors.Is(err, ErrExecutionNotFound) {
		t.Fatal("result escaped room", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store = NewSQLite(db)
	if err := store.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	read, err := store.GetExecution(t.Context(), r.ID, run.Status.ID)
	if err != nil || !reflect.DeepEqual(read, run) {
		t.Fatalf("reopened result differs: %+v error=%v", read, err)
	}
	room, _ := store.GetRoom(t.Context(), r.ID)
	if room.State != "interrupted" || room.Reason != "server_restarted" {
		t.Fatal(room)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := store.ListExecutions(ctx, r.ID, 1, 0); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation ignored", err)
	}
}

func TestRoomExpiryRetainsHistoryAndDoesNotRewriteClosedRooms(t *testing.T) {
	db, store := historyDB(t)
	m, now := testManager(t)
	m.history = store
	r, err := m.CreateRoom(t.Context(), "owner", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(EmptyTTL)
	m.sweep()
	if _, err := m.Join(r.AccessCode, "Ana"); !errors.Is(err, ErrNotFound) {
		t.Fatal("expired runtime restored", err)
	}
	read, err := store.GetRoom(t.Context(), r.RoomID)
	if err != nil || read.State != "expired" || read.Reason != "room_expired" {
		t.Fatal(read, err)
	}
	closed, err := m.CloseRoom(t.Context(), r.RoomID, "owner")
	if err != nil || closed.State != "expired" || !closed.ClosedAt.Equal(*read.ClosedAt) {
		t.Fatal("expired history changed", closed, err)
	}
	var sensitive int
	if err := db.SQL().QueryRow(`SELECT count(*) FROM pragma_table_info('room_records') WHERE name LIKE '%token%' OR name LIKE '%code%' OR name LIKE '%document%'`).Scan(&sensitive); err != nil || sensitive != 0 {
		t.Fatal("runtime credential or replica persisted", sensitive, err)
	}
	r, err = m.CreateRoom(t.Context(), "owner", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	closed, err = m.CloseRoom(t.Context(), r.RoomID, "owner")
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(EmptyTTL)
	m.sweep()
	m.Stop()
	if err := store.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	read, err = store.GetRoom(t.Context(), r.RoomID)
	if err != nil || read.State != "closed" || read.Reason != "owner_closed" || !read.ClosedAt.Equal(*closed.ClosedAt) {
		t.Fatal("close became expiry or shutdown", read, err)
	}
}
