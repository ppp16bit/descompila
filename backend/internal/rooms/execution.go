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
	ErrExecutionChanged  = errors.New("execution is no longer waiting for input")
	ErrSourceLimit       = errors.New("source too large")
	ErrInvalidInputs     = errors.New("invalid UTF-8 input")
)

const MaxRoomExecutions = 20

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
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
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
	return m.startExecutionLocked(r, p, expectedSource, revision, nil, execute)
}

// ContinueExecution appends a reply and starts a new run from the captured
// source. Both changes commit together after checking the run and its inputs.
func (m *Manager) ContinueExecution(id, token, executionID, value string, execute ExecuteFunc) (ExecutionStatus, Inputs, error) {
	if !utf8.ValidString(value) {
		return ExecutionStatus{}, Inputs{}, ErrInvalidInputs
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, p, err := m.authorizedLocked(id, token)
	if err != nil {
		return ExecutionStatus{}, Inputs{}, err
	}
	run := r.execution
	if run == nil || run.Status.ID != executionID || run.Status.State != "finished" || run.Result == nil ||
		execution.ClassifyError(run.Result.Language) != execution.ErrorInputExhausted {
		return ExecutionStatus{}, Inputs{}, ErrExecutionChanged
	}
	status, err := m.startExecutionLocked(r, p, run.Snapshot.Source, run.Snapshot.InputsRevision, &value, execute)
	if err != nil {
		return ExecutionStatus{}, Inputs{}, err
	}
	return status, Inputs{Revision: r.inputsRevision, Values: copyInputs(r.inputs)}, nil
}

func (m *Manager) startExecutionLocked(r *room, p *member, expectedSource string, revision uint64, additionalInput *string, execute ExecuteFunc) (ExecutionStatus, error) {
	if r.execution != nil && r.execution.Status.State != "finished" {
		return ExecutionStatus{}, ErrExecutionActive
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
	inputs := copyInputs(r.inputs)
	if additionalInput != nil {
		inputs = append(inputs, *additionalInput)
		if err := execution.ValidateInputs(inputs); err != nil {
			return ExecutionStatus{}, err
		}
	}
	executionID, err := randomID(16)
	if err != nil {
		return ExecutionStatus{}, err
	}
	release := m.executionBudget.TryAcquire()
	if release == nil {
		return ExecutionStatus{}, execution.ErrBusy
	}
	if additionalInput != nil {
		r.inputs = copyInputs(inputs)
		r.inputsRevision++
	}
	hash := sha256.Sum256([]byte(source))
	run := &roomExecution{RoomExecution: RoomExecution{
		Status:   ExecutionStatus{ID: executionID, State: "running", ParticipantID: p.id, ParticipantName: p.name, UserID: p.userID, CreatedAt: m.now().UTC()},
		Snapshot: ExecutionSnapshot{source, hex.EncodeToString(hash[:]), inputs, r.inputsRevision},
	}, done: make(chan struct{})}
	if r.execution != nil {
		if len(r.pastExecutions) == MaxRoomExecutions-1 {
			copy(r.pastExecutions, r.pastExecutions[1:])
			r.pastExecutions[len(r.pastExecutions)-1] = r.execution.RoomExecution
		} else {
			r.pastExecutions = append(r.pastExecutions, r.execution.RoomExecution)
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
		m.activeExecutions--
		release()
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
	if r.execution == nil {
		return nil, nil
	}
	status := copyStatus(r.execution.Status)
	return &status, nil
}

func (m *Manager) GetExecution(id, token, executionID string) (RoomExecution, error) {
	return m.getExecution(id, token, "", executionID)
}

func (m *Manager) OwnedExecution(ctx context.Context, id, userID, executionID string) (RoomExecution, error) {
	if err := ctx.Err(); err != nil {
		return RoomExecution{}, err
	}
	return m.getExecution(id, "", userID, executionID)
}

func (m *Manager) getExecution(id, token, userID, executionID string) (RoomExecution, error) {
	m.mu.Lock()
	m.sweepLocked(m.now())
	var r *room
	var err error
	if token == "" && userID != "" {
		r, err = m.ownedRoomLocked(id, userID)
	} else {
		r, _, err = m.credentialLocked(id, token)
	}
	if err != nil {
		m.mu.Unlock()
		return RoomExecution{}, err
	}
	var value RoomExecution
	if r.execution != nil && r.execution.Status.ID == executionID {
		value = r.execution.RoomExecution
	} else {
		for _, previous := range r.pastExecutions {
			if previous.Status.ID == executionID {
				value = previous
				break
			}
		}
	}
	m.mu.Unlock()
	if value.Status.ID == "" {
		return RoomExecution{}, ErrExecutionNotFound
	}
	value.Status = copyStatus(value.Status)
	value.Snapshot.Inputs = copyInputs(value.Snapshot.Inputs)
	// The owned result is immutable after publication. Retain it locally and
	// clone outside the manager lock; no caller receives the stored graph.
	value.Result, err = execution.CloneResult(value.Result)
	if err != nil {
		return RoomExecution{}, err
	}
	return value, nil
}
