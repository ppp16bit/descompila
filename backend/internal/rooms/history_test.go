package rooms

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	caminho "github.com/ppp16bit/tcc-project"
	"github.com/ppp16bit/tcc-project/backend/internal/database"
	"github.com/ppp16bit/tcc-project/backend/internal/execution"
)

func historyDB(t *testing.T) (*database.SQLite, *SQLiteStore) {
	t.Helper()
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "rooms.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	// Domain fixtures have no real credentials and exist only in this temporary DB.
	for _, id := range []string{"owner", "student", "other"} {
		if _, err := db.SQL().Exec(`INSERT INTO users VALUES (?,?,?,'test-only','aluno',?)`, id, id, id, stamp(time.Now())); err != nil {
			t.Fatal(err)
		}
	}
	return db, NewSQLite(db)
}

func persistentManager(t *testing.T) (*Manager, *SQLiteStore, *database.SQLite) {
	t.Helper()
	db, store := historyDB(t)
	m := NewManagerWithHistory(store)
	t.Cleanup(func() {
		if err := m.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return m, store, db
}

func ownedRoom(t *testing.T, m *Manager) (Identity, Membership, Membership) {
	t.Helper()
	r, err := m.CreateRoom(t.Context(), "owner", CreateOptions{Title: "  Aula de lógica  "})
	if err != nil {
		t.Fatal(err)
	}
	a, err := m.JoinAccount(r.AccessCode, "owner", "Responsável")
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.Join(r.AccessCode, "Convidado")
	if err != nil {
		t.Fatal(err)
	}
	return r, a, b
}

func TestRoomHistoryRetainsSnapshotsDiagnosticsAndOrderedEvents(t *testing.T) {
	m, store, _ := persistentManager(t)
	r, a, b := ownedRoom(t, m)
	record, err := store.GetRoom(t.Context(), r.RoomID)
	if err != nil || record.Title != "Aula de lógica" || record.OwnerUserID != "owner" || record.State != "open" {
		t.Fatal(record, err)
	}
	source := "var n: numero\nleia n\nexiba \"Dobro: ${n * 2}\""
	setRoomSource(t, m, r.RoomID, source)
	if _, err := m.UpdateInputs(r.RoomID, a.ResumeToken, 0, []string{"5"}); err != nil {
		t.Fatal(err)
	}
	first, err := m.StartExecution(r.RoomID, a.ResumeToken, source, 1, service().Execute)
	if err != nil {
		t.Fatal(err)
	}
	waitExecution(t, m, r.RoomID)
	saved, err := store.GetExecution(t.Context(), r.RoomID, first.ID)
	if err != nil || saved.Result == nil || saved.Result.Output != "Dobro: 10\n" || len(saved.Result.Events) == 0 || !saved.Result.Language.Succeeded() || saved.Status.UserID != "owner" || saved.Snapshot.Source != source || !reflect.DeepEqual(saved.Snapshot.Inputs, []string{"5"}) || saved.Snapshot.InputsRevision != 1 {
		t.Fatal(saved, err)
	}
	live, err := m.GetExecution(r.RoomID, b.ResumeToken, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(live.Result.Events)
	after, _ := json.Marshal(saved.Result.Events)
	if string(before) != string(after) || saved.Snapshot.SourceHash != live.Snapshot.SourceHash {
		t.Fatal("events changed after storage", string(after), string(before))
	}
	setRoomSource(t, m, r.RoomID, "exiba desconhecido")
	second, err := m.StartExecution(r.RoomID, b.ResumeToken, "exiba desconhecido", 1, service().Execute)
	if err != nil {
		t.Fatal(err)
	}
	waitExecution(t, m, r.RoomID)
	savedSecond, err := store.GetExecution(t.Context(), r.RoomID, second.ID)
	if err != nil || savedSecond.Status.UserID != "" || len(savedSecond.Result.Language.SemanticDiagnostics) == 0 || savedSecond.Result.Language.Succeeded() {
		t.Fatal(savedSecond, err)
	}
	old, err := m.GetExecution(r.RoomID, b.ResumeToken, first.ID)
	if err != nil || old.Result.Output != saved.Result.Output {
		t.Fatal("previous result vanished", old, err)
	}
	page, err := m.ExecutionHistory(t.Context(), r.RoomID, b.ResumeToken, "", 1, 1)
	if err != nil || len(page) != 1 || page[0].ID != first.ID {
		t.Fatal(page, err)
	}
	if _, err := m.GetExecution(r.RoomID, "wrong", first.ID); !errors.Is(err, ErrCredential) {
		t.Fatal("history bypassed participation", err)
	}
	if _, err := m.OwnedExecution(t.Context(), r.RoomID, "other", first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("another owner read history", err)
	}
	if _, err := m.CancelExecution(r.RoomID, b.ResumeToken, first.ID); !errors.Is(err, ErrExecutionNotFound) {
		t.Fatal("old ID affected current run", err)
	}
	old.Result.Output = "mutated"
	old.Snapshot.Inputs[0] = "mutated"
	again, err := m.GetExecution(r.RoomID, b.ResumeToken, first.ID)
	if err != nil || again.Result.Output != "Dobro: 10\n" || again.Snapshot.Inputs[0] != "5" {
		t.Fatal("history alias escaped", again, err)
	}
}

func TestRoomCloseStopsSocketsCancelsWorkerAndPreservesResult(t *testing.T) {
	m, store, _ := persistentManager(t)
	r, a, b := ownedRoom(t, m)
	connection, err := m.Connect(r.RoomID, b.ResumeToken, 123)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Release(connection)
	entered, finish := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-finish:
		default:
			close(finish)
		}
	}()
	status, err := m.StartExecution(r.RoomID, a.ResumeToken, "", 0, func(ctx context.Context, _ string, _ []string) execution.Result {
		close(entered)
		<-ctx.Done()
		<-finish
		return execution.Result{Output: "parcial\n", Events: []any{"primeiro"}, Language: caminho.ExecutionResult{Started: true, Cancelled: true, Err: ctx.Err()}}
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, entered)
	if _, err := m.CloseRoom(t.Context(), r.RoomID, "other"); !errors.Is(err, ErrNotFound) {
		t.Fatal("non-owner closed room", err)
	}
	if err := m.Leave(r.RoomID, a.ResumeToken); err != nil {
		t.Fatal(err)
	}
	closed, err := m.CloseRoom(t.Context(), r.RoomID, "owner")
	if err != nil || closed.State != "closed" || closed.Reason != "owner_closed" || closed.ClosedAt == nil {
		t.Fatal(closed, err)
	}
	waitSignal(t, connection.Peer.Done)
	for _, call := range []func() error{
		func() error { _, err := m.Join(r.AccessCode, "Outra pessoa"); return err },
		func() error { _, err := m.Connect(r.RoomID, b.ResumeToken, 456); return err },
		func() error { _, err := m.UpdateInputs(r.RoomID, b.ResumeToken, 0, []string{"changed"}); return err },
		func() error {
			_, err := m.StartExecution(r.RoomID, b.ResumeToken, "", 0, service().Execute)
			return err
		},
	} {
		if err := call(); !errors.Is(err, ErrClosed) {
			t.Fatal("closed room accepted live operation", err)
		}
	}
	state, err := m.Get(r.RoomID, b.ResumeToken)
	if err != nil || state.Record.State != "closed" || state.Source != "" {
		t.Fatal(state, err)
	}
	again, err := m.CloseRoom(t.Context(), r.RoomID, "owner")
	if err != nil || !closed.ClosedAt.Equal(*again.ClosedAt) {
		t.Fatal("close was not idempotent", again, err)
	}
	close(finish)
	waitExecution(t, m, r.RoomID)
	result, err := store.GetExecution(t.Context(), r.RoomID, status.ID)
	if err != nil || result.Status.State != "finished" || result.Status.CancellationReason != "owner_closed" || result.Result.Output != "parcial\n" || !result.Result.Language.Cancelled {
		t.Fatal(result, err)
	}
	if _, err := m.OwnedExecution(t.Context(), r.RoomID, "owner", status.ID); err != nil {
		t.Fatal("owner leaving lost history", err)
	}
}

func TestRoomPersistenceRecoveryDoesNotResumeDocumentsOrCredentials(t *testing.T) {
	_, store := historyDB(t)
	record := Record{ID: "pending", InstanceID: "old-instance", Title: "Preservada", OwnerUserID: "owner", CreatedAt: time.Now().UTC()}
	if err := store.CreateRoom(t.Context(), record); err != nil {
		t.Fatal(err)
	}
	value := RoomExecution{Status: ExecutionStatus{ID: "run", ParticipantID: "participant", ParticipantName: "Nome original", UserID: "student", CreatedAt: time.Now().UTC()}, Snapshot: ExecutionSnapshot{Source: "# á\nexiba 1", SourceHash: "recorded", Inputs: []string{"", " á\n"}, InputsRevision: 4}}
	if err := store.CreateExecution(t.Context(), record.ID, value); err != nil {
		t.Fatal(err)
	}
	if err := store.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetExecution(t.Context(), record.ID, value.Status.ID)
	if err != nil || got.Status.State != "interrupted" || got.Status.FinishedAt == nil || got.Status.CancellationReason != "server_restarted" || got.Result != nil || !reflect.DeepEqual(value.Snapshot, got.Snapshot) || got.Status.ParticipantName != value.Status.ParticipantName || got.Status.UserID != "student" {
		t.Fatal(got, err)
	}
	room, _ := store.GetRoom(t.Context(), record.ID)
	if room.State != "interrupted" || room.Reason != "server_restarted" {
		t.Fatal(room)
	}
	if err := store.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	again, _ := store.GetExecution(t.Context(), record.ID, value.Status.ID)
	if !again.Status.FinishedAt.Equal(*got.Status.FinishedAt) {
		t.Fatal("recovery changed final status")
	}
	m := NewManagerWithHistory(store)
	defer m.Shutdown(context.Background())
	if _, err := m.Get(record.ID, "old-token"); !errors.Is(err, ErrNotFound) {
		t.Fatal("history restored an unauthenticated replica", err)
	}
	if _, err := m.OwnedExecution(t.Context(), record.ID, "owner", value.Status.ID); err != nil {
		t.Fatal(err)
	}
}

type failingHistory struct {
	HistoryStore
	stage string
}

func (f failingHistory) CreateRoom(ctx context.Context, r Record) error {
	if f.stage == "room" {
		return errors.New("disk failure")
	}
	return f.HistoryStore.CreateRoom(ctx, r)
}
func (f failingHistory) CreateExecution(ctx context.Context, id string, r RoomExecution) error {
	if f.stage == "start" {
		return errors.New("disk failure")
	}
	return f.HistoryStore.CreateExecution(ctx, id, r)
}
func (f failingHistory) FinishExecution(ctx context.Context, id string, r RoomExecution) error {
	if f.stage == "finish" {
		return errors.New("disk failure")
	}
	return f.HistoryStore.FinishExecution(ctx, id, r)
}
func (f failingHistory) EndRoom(ctx context.Context, id, state, reason string, at time.Time) error {
	if f.stage == "close" {
		return errors.New("disk failure")
	}
	return f.HistoryStore.EndRoom(ctx, id, state, reason, at)
}

func TestRoomStorageFailuresNeverAdmitUnrecordedWorkOrPublishUnsavedResults(t *testing.T) {
	for _, stage := range []string{"room", "start", "finish", "close"} {
		t.Run(stage, func(t *testing.T) {
			_, store := historyDB(t)
			m := NewManagerWithHistory(failingHistory{store, stage})
			defer m.Shutdown(context.Background())
			r, err := m.CreateRoom(t.Context(), "owner", CreateOptions{})
			if stage == "room" {
				if !errors.Is(err, ErrStorage) || len(m.rooms) != 0 {
					t.Fatal("failed room was admitted", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			p, _ := m.Join(r.AccessCode, "Convidado")
			if stage == "close" {
				if _, err := m.CloseRoom(t.Context(), r.RoomID, "owner"); !errors.Is(err, ErrStorage) {
					t.Fatal(err)
				}
				state, err := m.Get(r.RoomID, p.ResumeToken)
				if err != nil || state.Record.State != "open" {
					t.Fatal("failed close changed runtime", state, err)
				}
				return
			}
			status, err := m.StartExecution(r.RoomID, p.ResumeToken, "", 0, service().Execute)
			if stage == "start" {
				if !errors.Is(err, ErrStorage) || m.activeExecutions != 0 || m.rooms[r.RoomID].execution != nil {
					t.Fatal("unrecorded worker started", status, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			waitExecution(t, m, r.RoomID)
			if _, err := m.GetExecution(r.RoomID, p.ResumeToken, status.ID); !errors.Is(err, ErrStorage) {
				t.Fatal("unsaved result published", err)
			}
			if _, err := m.OwnedExecution(t.Context(), r.RoomID, "owner", status.ID); !errors.Is(err, ErrStorage) {
				t.Fatal("owner saw unsaved status", err)
			}
			if _, err := m.CurrentExecution(r.RoomID, p.ResumeToken); !errors.Is(err, ErrStorage) {
				t.Fatal(err)
			}
			if _, err := m.StartExecution(r.RoomID, p.ResumeToken, "", 0, service().Execute); !errors.Is(err, ErrStorage) {
				t.Fatal("failed run was overwritten", err)
			}
			pending, err := store.GetExecution(t.Context(), r.RoomID, status.ID)
			if err != nil || pending.Status.State != "running" || pending.Result != nil {
				t.Fatal(pending, err)
			}
			if _, err := m.Create(); !errors.Is(err, ErrStorage) {
				t.Fatal("background storage failure admitted new room", err)
			}
			m.mu.Lock()
			future := m.now().Add(EmptyTTL)
			m.now = func() time.Time { return future }
			m.mu.Unlock()
			m.sweep()
			if _, err := m.OwnedExecution(t.Context(), r.RoomID, "owner", status.ID); !errors.Is(err, ErrStorage) {
				t.Fatal("expired runtime exposed orphaned running status", err)
			}
			if err := m.Shutdown(context.Background()); !errors.Is(err, ErrStorage) {
				t.Fatal("shutdown lost storage error", err)
			}
			if err := store.Recover(t.Context()); err != nil {
				t.Fatal(err)
			}
			pending, _ = store.GetExecution(t.Context(), r.RoomID, status.ID)
			if pending.Status.State != "interrupted" {
				t.Fatal(pending)
			}
		})
	}
}

func TestRoomTitleValidation(t *testing.T) {
	m := NewManager()
	defer m.Shutdown(context.Background())
	for _, title := range []string{strings.Repeat("á", 101), "linha\nnova", "\xff"} {
		if _, err := m.CreateRoom(t.Context(), "owner", CreateOptions{Title: title}); !errors.Is(err, ErrTitle) {
			t.Fatal("invalid title accepted", err)
		}
	}
}
