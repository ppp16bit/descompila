package rooms

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/ppp16bit/tcc-project/backend/internal/execution"
)

var (
	ErrInputsConflict    = errors.New("inputs revision conflict")
	ErrSourceConflict    = errors.New("document differs from expected source")
	ErrExecutionActive   = errors.New("execution already active")
	ErrExecutionNotFound = errors.New("execution not found")
	ErrSourceLimit       = errors.New("source too large")
	ErrInvalidInputs     = errors.New("invalid UTF-8 input")
)

type Inputs struct {
	Revision uint64
	Values   []string
}

type ExecutionStatus struct {
	ID                 string
	State              string // running, cancelling, finished, interrupted (recovered history)
	ParticipantID      string
	ParticipantName    string
	UserID             string
	CreatedAt          time.Time
	FinishedAt         *time.Time
	CancellationReason string
}

type ExecutionSnapshot struct {
	Source         string
	SourceHash     string
	Inputs         []string
	InputsRevision uint64
}

type RoomExecution struct {
	Status   ExecutionStatus
	Snapshot ExecutionSnapshot
	Result   *execution.Result
}

type roomExecution struct {
	RoomExecution
	ctx        context.Context
	cancel     context.CancelFunc
	done       chan struct{}
	storageErr error
}

type ExecuteFunc func(context.Context, string, []string) execution.Result

func copyInputs(values []string) []string { return append([]string{}, values...) }

func (m *Manager) GetInputs(id, token string) (Inputs, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, _, err := m.credentialLocked(id, token)
	if err != nil {
		return Inputs{}, err
	}
	return Inputs{r.inputsRevision, copyInputs(r.inputs)}, nil
}

func (m *Manager) UpdateInputs(id, token string, revision uint64, values []string) (Inputs, error) {
	if err := execution.ValidateInputs(values); err != nil {
		return Inputs{}, err
	}
	for _, value := range values {
		if !utf8.ValidString(value) {
			return Inputs{}, ErrInvalidInputs
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, _, err := m.authorizedLocked(id, token)
	if err != nil {
		return Inputs{}, err
	}
	if r.inputsRevision != revision {
		return Inputs{}, ErrInputsConflict
	}
	r.inputs = copyInputs(values)
	r.inputsRevision++
	return Inputs{r.inputsRevision, copyInputs(r.inputs)}, nil
}

// StartExecution compares client expectations, captures source + inputs and
// reserves the only execution slot atomically. No client source is executed.
// The supplied executor is infrastructure owned by the HTTP registration.
func (m *Manager) StartExecution(id, token, expectedSource string, revision uint64, execute ExecuteFunc) (ExecutionStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, p, err := m.authorizedLocked(id, token)
	if err != nil {
		return ExecutionStatus{}, err
	}
	if m.storageErr != nil {
		return ExecutionStatus{}, ErrStorage
	}
	if r.execution != nil && r.execution.Status.State != "finished" {
		return ExecutionStatus{}, ErrExecutionActive
	}
	if r.execution != nil && r.execution.storageErr != nil {
		return ExecutionStatus{}, ErrStorage
	}
	if m.activeExecutions >= MaxRooms || execute == nil {
		return ExecutionStatus{}, ErrUnavailable
	}
	if r.inputsRevision != revision {
		return ExecutionStatus{}, ErrInputsConflict
	}
	// Lock order: Manager -> Document -> ygo. While Source reads the document,
	// the inputs cannot change. This is the snapshot's linearization point.
	source, err := r.doc.Source()
	if err != nil {
		return ExecutionStatus{}, err
	}
	if source != expectedSource {
		return ExecutionStatus{}, ErrSourceConflict
	}
	if len(source) > execution.MaxSourceBytes {
		return ExecutionStatus{}, ErrSourceLimit
	}
	executionID, err := randomID(16)
	if err != nil {
		return ExecutionStatus{}, err
	}
	hash := sha256.Sum256([]byte(source))
	run := &roomExecution{RoomExecution: RoomExecution{
		Status:   ExecutionStatus{ID: executionID, State: "running", ParticipantID: p.id, ParticipantName: p.name, UserID: p.userID, CreatedAt: m.now().UTC()},
		Snapshot: ExecutionSnapshot{source, hex.EncodeToString(hash[:]), copyInputs(r.inputs), r.inputsRevision},
	}, done: make(chan struct{})}
	if m.history != nil {
		ctx, cancel := storageContext()
		err := m.history.CreateExecution(ctx, id, run.RoomExecution)
		cancel()
		if err != nil {
			return ExecutionStatus{}, errors.Join(ErrStorage, err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), m.executionTimeout)
	run.ctx, run.cancel = ctx, cancel
	r.execution = run
	m.activeExecutions++
	m.workers.Add(1)
	go func() {
		defer m.workers.Done()
		defer cancel()
		// The executor never touches room/document state. Expiry may discard
		// the CRDT immediately; this worker retains only its immutable snapshot.
		result := execute(ctx, source, copyInputs(run.Snapshot.Inputs))
		// Take ownership before publication: even a producer retaining its
		// slices/maps cannot subsequently modify the stored result. Producers
		// must not mutate their data while this synchronous handoff is copying.
		owned, copyErr := execution.CloneResult(&result)
		if copyErr != nil {
			owned.Language.Err = errors.Join(owned.Language.Err, copyErr)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		finished := m.now().UTC()
		run.Result = owned
		run.Status.State = "finished"
		run.Status.FinishedAt = &finished
		if owned.Language.Cancelled || execution.ClassifyError(owned.Language) == execution.ErrorCancelled {
			if run.Status.CancellationReason == "" {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					run.Status.CancellationReason = "deadline_exceeded"
				} else {
					run.Status.CancellationReason = "cancelled"
				}
			}
		} else {
			// A cancel requested after the executor completed cannot change its
			// successful result or turn a quota failure into cancellation.
			run.Status.CancellationReason = ""
		}
		if m.history != nil {
			ctx, cancel := storageContext()
			err := m.history.FinishExecution(ctx, id, run.RoomExecution)
			cancel()
			if err != nil {
				run.storageErr = errors.Join(ErrStorage, err)
				m.storageErr = errors.Join(m.storageErr, run.storageErr)
			}
		}
		m.activeExecutions--
		close(run.done)
	}()
	return run.Status, nil
}

func cancelExecution(r *room, reason string) {
	if r.execution != nil && r.execution.Status.State != "finished" {
		if r.execution.Status.CancellationReason == "" {
			if errors.Is(r.execution.ctx.Err(), context.DeadlineExceeded) {
				reason = "deadline_exceeded"
			}
			r.execution.Status.CancellationReason = reason
		}
		r.execution.Status.State = "cancelling"
		r.execution.cancel()
	}
}

func (m *Manager) CancelExecution(id, token, executionID string) (ExecutionStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, _, err := m.credentialLocked(id, token)
	if err != nil {
		return ExecutionStatus{}, err
	}
	if r.execution == nil || r.execution.Status.ID != executionID {
		return ExecutionStatus{}, ErrExecutionNotFound
	}
	if r.execution.storageErr != nil {
		return ExecutionStatus{}, ErrStorage
	}
	cancelExecution(r, "cancelled")
	return copyStatus(r.execution.Status), nil
}

func copyStatus(status ExecutionStatus) ExecutionStatus {
	if status.FinishedAt != nil {
		finished := *status.FinishedAt
		status.FinishedAt = &finished
	}
	return status
}

func (m *Manager) CurrentExecution(id, token string) (*ExecutionStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, _, err := m.credentialLocked(id, token)
	if err != nil {
		return nil, err
	}
	if m.storageErr != nil {
		return nil, ErrStorage
	}
	if r.execution == nil {
		return nil, nil
	}
	if r.execution.storageErr != nil {
		return nil, ErrStorage
	}
	status := copyStatus(r.execution.Status)
	return &status, nil
}

func (m *Manager) GetExecution(id, token, executionID string) (RoomExecution, error) {
	m.mu.Lock()
	m.sweepLocked(m.now())
	r, _, err := m.credentialLocked(id, token)
	if err != nil {
		m.mu.Unlock()
		return RoomExecution{}, err
	}
	if m.storageErr != nil {
		m.mu.Unlock()
		return RoomExecution{}, ErrStorage
	}
	if r.execution == nil || r.execution.Status.ID != executionID {
		m.mu.Unlock()
		if m.history != nil {
			ctx, cancel := storageContext()
			defer cancel()
			return m.history.GetExecution(ctx, id, executionID)
		}
		return RoomExecution{}, ErrExecutionNotFound
	}
	if r.execution.storageErr != nil {
		m.mu.Unlock()
		return RoomExecution{}, ErrStorage
	}
	value := r.execution.RoomExecution
	value.Status = copyStatus(value.Status)
	value.Snapshot.Inputs = copyInputs(value.Snapshot.Inputs)
	m.mu.Unlock()
	// The owned result is immutable after publication. Retain it locally and
	// clone outside the manager lock; no caller receives the stored graph.
	value.Result, err = execution.CloneResult(value.Result)
	if err != nil {
		return RoomExecution{}, err
	}
	return value, nil
}
