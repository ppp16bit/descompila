package rooms

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/execution"
	caminho "github.com/ppp16bit/descompila/caminho"
	"github.com/reearth/ygo/crdt"
	ysync "github.com/reearth/ygo/sync"
)

func service() *execution.Service {
	return execution.NewService(func(e caminho.Event) (any, error) { return e.Category, nil })
}

func setRoomSource(t *testing.T, m *Manager, id, source string) {
	t.Helper()
	m.mu.Lock()
	d := m.rooms[id].doc
	m.mu.Unlock()
	p, err := d.Add("test", "test", "#555555", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Remove(p)
	replica := crdt.New()
	defer replica.Destroy()
	d.mu.Lock()
	state := crdt.EncodeStateAsUpdateV1(d.doc, nil)
	d.mu.Unlock()
	if err := crdt.ApplyUpdateV1(replica, state, nil); err != nil {
		t.Fatal(err)
	}
	text := replica.GetText("source")
	length := text.Len()
	replica.Transact(func(tx *crdt.Transaction) { text.Delete(tx, 0, length); text.Insert(tx, 0, source, nil) })
	if err := d.Receive(p, frame(0, ysync.EncodeUpdate(replica.EncodeStateAsUpdate()), false)); err != nil {
		t.Fatal(err)
	}
}

func waitSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for controlled worker")
	}
}

func waitExecution(t *testing.T, m *Manager, id string) {
	t.Helper()
	m.mu.Lock()
	done := m.rooms[id].execution.done
	m.mu.Unlock()
	waitSignal(t, done)
}

func TestSharedInputsRevisionAndPreservation(t *testing.T) {
	m, _ := testManager(t)
	r, a := membership(t, m)
	b, _ := m.Join(r.AccessCode, "Bia")
	initial, err := m.GetInputs(r.RoomID, a.ResumeToken)
	if err != nil || initial.Values == nil || len(initial.Values) != 0 || initial.Revision != 0 {
		t.Fatalf("initial=%+v %v", initial, err)
	}
	values := []string{"", "  á a\u0301 😀\n "}
	value, err := m.UpdateInputs(r.RoomID, a.ResumeToken, 0, values)
	if err != nil || value.Revision != 1 || !reflect.DeepEqual(value.Values, values) {
		t.Fatalf("update=%+v %v", value, err)
	}
	values[0] = "mutated"
	value.Values[1] = "mutated"
	read, _ := m.GetInputs(r.RoomID, b.ResumeToken)
	if !reflect.DeepEqual(read.Values, []string{"", "  á a\u0301 😀\n "}) {
		t.Fatal("input aliases escaped")
	}
	start := make(chan struct{})
	errorsCh := make(chan error, 2)
	for _, p := range []Membership{a, b} {
		go func(p Membership) {
			<-start
			_, err := m.UpdateInputs(r.RoomID, p.ResumeToken, 1, []string{p.Name})
			errorsCh <- err
		}(p)
	}
	close(start)
	e1, e2 := <-errorsCh, <-errorsCh
	if !(e1 == nil && errors.Is(e2, ErrInputsConflict) || e2 == nil && errors.Is(e1, ErrInputsConflict)) {
		t.Fatalf("concurrent updates: %v %v", e1, e2)
	}
	before, _ := m.GetInputs(r.RoomID, a.ResumeToken)
	overTotal := make([]string, 17)
	for i := range overTotal {
		overTotal[i] = strings.Repeat("a", 4096)
	}
	for _, bad := range [][]string{make([]string, 257), {strings.Repeat("é", 2049)}, overTotal} {
		if _, err := m.UpdateInputs(r.RoomID, a.ResumeToken, before.Revision, bad); err == nil {
			t.Fatal("quota accepted")
		}
	}
	after, _ := m.GetInputs(r.RoomID, a.ResumeToken)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("invalid inputs changed state")
	}
}

func TestReplyToRoomInputLeavesStateUntouchedAfterConflict(t *testing.T) {
	for _, scenario := range []struct {
		name string
		want error
	}{
		{"source", ErrSourceConflict},
		{"inputs", ErrInputsConflict},
		{"busy", execution.ErrBusy},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			m, _ := testManager(t)
			m.executionBudget = execution.NewBudget(1)
			room, person := membership(t, m)
			const source = "var nome: texto\nleia nome\nescreva nome"
			setRoomSource(t, m, room.RoomID, source)
			execute := service().Execute
			waiting, err := m.StartExecution(room.RoomID, person.ResumeToken, source, 0, execute)
			if err != nil {
				t.Fatal(err)
			}
			waitExecution(t, m, room.RoomID)
			switch scenario.name {
			case "source":
				setRoomSource(t, m, room.RoomID, "escreva 0")
			case "inputs":
				if _, err := m.UpdateInputs(room.RoomID, person.ResumeToken, 0, []string{"alterada"}); err != nil {
					t.Fatal(err)
				}
			case "busy":
				release := m.executionBudget.TryAcquire()
				if release == nil {
					t.Fatal("finished execution kept its slot")
				}
				defer release()
			}
			before, err := m.GetInputs(room.RoomID, person.ResumeToken)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := m.ContinueExecution(room.RoomID, person.ResumeToken, waiting.ID, "resposta", execute); !errors.Is(err, scenario.want) {
				t.Fatalf("want %v, got %v", scenario.want, err)
			}
			after, err := m.GetInputs(room.RoomID, person.ResumeToken)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("rejected reply changed inputs: before=%+v after=%+v err=%v", before, after, err)
			}
			workspace, err := m.GetWorkspace(room.RoomID, person.ResumeToken, person.UserID)
			current := workspace.Execution
			if err != nil || current == nil || current.ID != waiting.ID || current.State != "finished" {
				t.Fatalf("rejected reply changed execution: %+v, %v", current, err)
			}
		})
	}
}

func TestSharedExecutionAdmissionSnapshotAndCancellation(t *testing.T) {
	m, _ := testManager(t)
	r, a := membership(t, m)
	b, _ := m.Join(r.AccessCode, "Bia")
	source := "var valor: numero\nleia valor\nescreva valor * 2"
	setRoomSource(t, m, r.RoomID, source)
	m.UpdateInputs(r.RoomID, a.ResumeToken, 0, []string{"5"})
	if _, err := m.StartExecution(r.RoomID, a.ResumeToken, source+"\n", 1, service().Execute); !errors.Is(err, ErrSourceConflict) {
		t.Fatal(err)
	}
	if _, err := m.StartExecution(r.RoomID, a.ResumeToken, source, 0, service().Execute); !errors.Is(err, ErrInputsConflict) {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	execute := func(ctx context.Context, s string, inputs []string) execution.Result {
		once.Do(func() { close(entered) })
		<-release
		return service().Execute(ctx, s, inputs)
	}
	start := make(chan struct{})
	responses := make(chan struct {
		status ExecutionStatus
		err    error
	}, 2)
	for _, p := range []Membership{a, b} {
		go func(p Membership) {
			<-start
			status, err := m.StartExecution(r.RoomID, p.ResumeToken, source, 1, execute)
			responses <- struct {
				status ExecutionStatus
				err    error
			}{status, err}
		}(p)
	}
	close(start)
	one, two := <-responses, <-responses
	if one.err != nil {
		one, two = two, one
	}
	if one.err != nil || !errors.Is(two.err, ErrExecutionActive) {
		t.Fatalf("admission: %v %v", one.err, two.err)
	}
	waitSignal(t, entered)
	setRoomSource(t, m, r.RoomID, "escreva 99")
	m.UpdateInputs(r.RoomID, b.ResumeToken, 1, []string{"8", "extra"})
	value, _ := m.GetExecution(r.RoomID, b.ResumeToken, one.status.ID)
	if value.Snapshot.Source != source || !reflect.DeepEqual(value.Snapshot.Inputs, []string{"5"}) || value.Snapshot.InputsRevision != 1 || value.Result != nil {
		t.Fatalf("snapshot=%+v", value)
	}
	// Requester leaving does not own the execution context.
	requester := a
	if one.status.ParticipantID == b.ParticipantID {
		requester = b
	}
	observer := b
	if requester.ParticipantID == b.ParticipantID {
		observer = a
	}
	if err := m.Leave(r.RoomID, requester.ResumeToken); err != nil {
		t.Fatal(err)
	}
	close(release)
	waitExecution(t, m, r.RoomID)
	value, err := m.GetExecution(r.RoomID, observer.ResumeToken, one.status.ID)
	if err != nil || value.Result.Output != "10\n" || !value.Result.Language.Succeeded() || value.Result.InputsConsumed != 1 || value.Result.InputsRemaining != 0 {
		t.Fatalf("execution=%+v err=%v", value, err)
	}
	oldID := one.status.ID
	// A cancel holds the execution slot until the worker actually exits.
	entered, cancelled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	status, err := m.StartExecution(r.RoomID, observer.ResumeToken, "escreva 99", 2, func(ctx context.Context, s string, in []string) execution.Result {
		close(entered)
		<-ctx.Done()
		close(cancelled)
		<-release
		return service().Execute(ctx, s, in)
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, entered)
	if _, err := m.CancelExecution(r.RoomID, observer.ResumeToken, oldID); !errors.Is(err, ErrExecutionNotFound) {
		t.Fatal("old cancel", err)
	}
	for i := 0; i < 2; i++ {
		current, err := m.CancelExecution(r.RoomID, observer.ResumeToken, status.ID)
		if err != nil || current.State != "cancelling" {
			t.Fatal(current, err)
		}
	}
	waitSignal(t, cancelled)
	if _, err := m.StartExecution(r.RoomID, observer.ResumeToken, "escreva 99", 2, service().Execute); !errors.Is(err, ErrExecutionActive) {
		t.Fatal("cancel released slot early", err)
	}
	close(release)
	waitExecution(t, m, r.RoomID)
	value, _ = m.GetExecution(r.RoomID, observer.ResumeToken, status.ID)
	if !value.Result.Language.Cancelled || value.Status.CancellationReason != "cancelled" || value.Status.State != "finished" {
		t.Fatalf("cancelled=%+v", value)
	}
	if _, err := m.CancelExecution(r.RoomID, observer.ResumeToken, status.ID); err != nil {
		t.Fatal("finished cancel not idempotent", err)
	}
}

func TestSharedExecutionErrorsLimitsDeadlineAndIsolation(t *testing.T) {
	cases := []struct {
		name, source string
		inputs       []string
		code         execution.ErrorCode
		diagnostic   string
	}{
		{"success", "var valor: numero\nleia valor\nescreva valor", []string{"8"}, "", ""},
		{"input", "escreva 1\nvar valor: texto\nleia valor\nescreva valor", nil, execution.ErrorInputExhausted, ""},
		{"lexical", "escreva @", nil, "", "lexical"},
		{"syntax", "escreva (", nil, "", "syntax"},
		{"semantic", "escreva valor", nil, "", "semantic"},
		{"runtime", "escreva 1 / 0", nil, "", "runtime"},
		{"steps", "enquanto verdadeiro:\n    var valor = 1", nil, execution.ErrorStepLimit, ""},
		{"output", "enquanto verdadeiro:\n    escreva \"" + strings.Repeat("x", 2048) + "\"", nil, execution.ErrorOutputLimit, ""},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := testManager(t)
			r, p := membership(t, m)
			setRoomSource(t, m, r.RoomID, tt.source)
			m.UpdateInputs(r.RoomID, p.ResumeToken, 0, tt.inputs)
			status, err := m.StartExecution(r.RoomID, p.ResumeToken, tt.source, 1, service().Execute)
			if err != nil {
				t.Fatal(err)
			}
			waitExecution(t, m, r.RoomID)
			value, _ := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
			if execution.ClassifyError(value.Result.Language) != tt.code {
				t.Fatalf("result=%+v", value.Result)
			}
			language := value.Result.Language
			count := map[string]int{"lexical": len(language.LexicalDiagnostics), "syntax": len(language.SyntacticDiagnostics), "semantic": len(language.SemanticDiagnostics), "runtime": len(language.RuntimeDiagnostics)}
			if tt.diagnostic != "" && count[tt.diagnostic] == 0 {
				t.Fatal("missing diagnostic")
			}
			if tt.name == "input" && value.Result.Output != "1\n" {
				t.Fatal("partial output lost")
			}
			if tt.name == "success" && (value.Result.Output != "8\n" || value.Result.InputsConsumed != 1) {
				t.Fatal("input not consumed")
			}
			r2, p2 := membership(t, m)
			if workspace, err := m.GetWorkspace(r2.RoomID, p2.ResumeToken, p2.UserID); err != nil || workspace.Execution != nil {
				t.Fatal("execution leaked between rooms")
			}
		})
	}
	m, _ := testManager(t)
	r, p := membership(t, m)
	setRoomSource(t, m, r.RoomID, "escreva 1")
	m.executionTimeout = -1
	status, err := m.StartExecution(r.RoomID, p.ResumeToken, "escreva 1", 0, service().Execute)
	if err != nil {
		t.Fatal(err)
	}
	waitExecution(t, m, r.RoomID)
	value, _ := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
	if !value.Result.Language.Cancelled || value.Status.CancellationReason != "deadline_exceeded" {
		t.Fatalf("deadline=%+v", value)
	}
}

func TestSharedExecutionExpiryAndShutdownWaitForWorker(t *testing.T) {
	for _, expiry := range []bool{false, true} {
		t.Run(map[bool]string{false: "shutdown", true: "expiry"}[expiry], func(t *testing.T) {
			m := NewManager()
			r, p := membership(t, m)
			setRoomSource(t, m, r.RoomID, "escreva 1")
			cancelled, release := make(chan struct{}), make(chan struct{})
			_, err := m.StartExecution(r.RoomID, p.ResumeToken, "escreva 1", 0, func(ctx context.Context, s string, in []string) execution.Result {
				<-ctx.Done()
				close(cancelled)
				<-release
				return service().Execute(ctx, s, in)
			})
			if err != nil {
				t.Fatal(err)
			}
			m.mu.Lock()
			run := m.rooms[r.RoomID].execution
			doc := m.rooms[r.RoomID].doc
			m.mu.Unlock()
			if expiry {
				m.mu.Lock()
				m.rooms[r.RoomID].emptyAt = time.Now().Add(-EmptyTTL)
				m.sweepLocked(time.Now())
				m.mu.Unlock()
				if _, err := m.GetWorkspace(r.RoomID, p.ResumeToken, p.UserID); !errors.Is(err, ErrNotFound) {
					t.Fatal(err)
				}
			}
			stopped := make(chan error, 1)
			go func() { stopped <- m.Shutdown(context.Background()) }()
			waitSignal(t, cancelled)
			waitSignal(t, m.stop)
			if _, err := doc.Source(); !errors.Is(err, ErrUnavailable) {
				t.Fatal("document not closed", err)
			}
			select {
			case err := <-stopped:
				t.Fatal("shutdown failed to wait", err)
			default:
			}
			if _, err := m.StartExecution(r.RoomID, p.ResumeToken, "escreva 1", 0, service().Execute); !errors.Is(err, ErrUnavailable) {
				t.Fatal(err)
			}
			close(release)
			waitSignal(t, run.done)
			select {
			case err := <-stopped:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("shutdown deadlock")
			}
			if run.Snapshot.Source != "escreva 1" || run.Result == nil {
				t.Fatal("worker accessed discarded room state")
			}
		})
	}
}

func TestSharedExecutionDeadlineBeforeCancelAndLateSuccessfulCancel(t *testing.T) {
	for _, deadline := range []bool{true, false} {
		t.Run(map[bool]string{true: "deadline_first", false: "already_computed"}[deadline], func(t *testing.T) {
			m, _ := testManager(t)
			r, p := membership(t, m)
			setRoomSource(t, m, r.RoomID, "escreva 1")
			computed, release := make(chan struct{}), make(chan struct{})
			if deadline {
				m.executionTimeout = -1
			}
			status, err := m.StartExecution(r.RoomID, p.ResumeToken, "escreva 1", 0, func(ctx context.Context, s string, in []string) execution.Result {
				result := service().Execute(ctx, s, in)
				close(computed)
				<-release
				return result
			})
			if err != nil {
				t.Fatal(err)
			}
			waitSignal(t, computed)
			if _, err := m.CancelExecution(r.RoomID, p.ResumeToken, status.ID); err != nil {
				t.Fatal(err)
			}
			close(release)
			waitExecution(t, m, r.RoomID)
			value, _ := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
			if deadline {
				if value.Status.CancellationReason != "deadline_exceeded" || !value.Result.Language.Cancelled {
					t.Fatal("deadline cause replaced")
				}
			} else if !value.Result.Language.Succeeded() || value.Status.CancellationReason != "" {
				t.Fatal("late cancel reclassified completed result")
			}
		})
	}
}

func TestExpiredExecutionsKeepGlobalSlotsUntilWorkersExit(t *testing.T) {
	m, _ := testManager(t)
	release := make(chan struct{})
	var done []<-chan struct{}
	for i := 0; i < MaxRooms; i++ {
		r, p := membership(t, m)
		if _, err := m.StartExecution(r.RoomID, p.ResumeToken, "", 0, func(ctx context.Context, s string, in []string) execution.Result {
			<-release
			return service().Execute(ctx, s, in)
		}); err != nil {
			t.Fatal(err)
		}
		m.mu.Lock()
		done = append(done, m.rooms[r.RoomID].execution.done)
		m.rooms[r.RoomID].emptyAt = m.now().Add(-EmptyTTL)
		m.sweepLocked(m.now())
		m.mu.Unlock()
	}
	r, p := membership(t, m)
	if _, err := m.StartExecution(r.RoomID, p.ResumeToken, "", 0, service().Execute); !errors.Is(err, ErrUnavailable) {
		t.Fatal("expired workers released slots prematurely", err)
	}
	close(release)
	for _, worker := range done {
		waitSignal(t, worker)
	}
	if _, err := m.StartExecution(r.RoomID, p.ResumeToken, "", 0, service().Execute); err != nil {
		t.Fatal(err)
	}
	waitExecution(t, m, r.RoomID)
}

func TestSharedExecutionExpiredDeadlineStillReturnsAnalysisDiagnostics(t *testing.T) {
	for _, source := range []string{"escreva @", "escreva (", "escreva ausente"} {
		m, _ := testManager(t)
		r, p := membership(t, m)
		setRoomSource(t, m, r.RoomID, source)
		m.executionTimeout = -1
		status, err := m.StartExecution(r.RoomID, p.ResumeToken, source, 0, service().Execute)
		if err != nil {
			t.Fatal(err)
		}
		waitExecution(t, m, r.RoomID)
		value, _ := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
		language := value.Result.Language
		if language.Started || language.Cancelled || language.Err != nil || len(value.Result.Events) != 0 || value.Result.InputsConsumed != 0 || len(language.LexicalDiagnostics)+len(language.SyntacticDiagnostics)+len(language.SemanticDiagnostics) == 0 {
			t.Fatalf("validation contract changed: %+v", value.Result)
		}
	}
}
