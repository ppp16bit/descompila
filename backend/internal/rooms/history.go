package rooms

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	ErrClosed    = errors.New("room closed")
	ErrForbidden = errors.New("room management not permitted")
	ErrTitle     = errors.New("invalid room title")
	ErrStorage   = errors.New("room history unavailable")
)

type CreateOptions struct {
	Title string
}

type Record struct {
	ID, InstanceID, Title, OwnerUserID string
	State, Reason                      string
	CreatedAt                          time.Time
	ClosedAt                           *time.Time
}

type HistoryStore interface {
	CreateRoom(context.Context, Record) error
	EndRoom(context.Context, string, string, string, time.Time) error
	GetRoom(context.Context, string) (Record, error)
	ListOwned(context.Context, string, int, int) ([]Record, error)
	CreateExecution(context.Context, string, RoomExecution) error
	FinishExecution(context.Context, string, RoomExecution) error
	GetExecution(context.Context, string, string) (RoomExecution, error)
	ListExecutions(context.Context, string, int, int) ([]ExecutionStatus, error)
}

func storageContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func validateTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if !utf8.ValidString(title) || utf8.RuneCountInString(title) > 100 || strings.ContainsFunc(title, unicode.IsControl) {
		return "", ErrTitle
	}
	return title, nil
}

// No CRDT state or participation token is restored from history. A restarted
// server uses new rooms/instances; old records are accessible only by the owner.
func (m *Manager) OwnedRooms(ctx context.Context, userID string, limit, offset int) ([]Record, error) {
	if userID == "" {
		return nil, ErrForbidden
	}
	if m.history == nil {
		return nil, ErrStorage
	}
	if err := m.checkPersistence("", ""); err != nil {
		return nil, err
	}
	return m.history.ListOwned(ctx, userID, limit, offset)
}

func (m *Manager) ownedRecord(ctx context.Context, id, userID string) (Record, error) {
	if m.history == nil || userID == "" {
		return Record{}, ErrNotFound
	}
	value, err := m.history.GetRoom(ctx, id)
	if err != nil {
		return Record{}, err
	}
	if value.OwnerUserID != userID {
		return Record{}, ErrNotFound
	}
	return value, nil
}

func (m *Manager) OwnedExecution(ctx context.Context, id, userID, executionID string) (RoomExecution, error) {
	if _, err := m.ownedRecord(ctx, id, userID); err != nil {
		return RoomExecution{}, err
	}
	if err := m.checkPersistence(id, executionID); err != nil {
		return RoomExecution{}, err
	}
	return m.history.GetExecution(ctx, id, executionID)
}

func (m *Manager) ExecutionHistory(ctx context.Context, id, token, userID string, limit, offset int) ([]ExecutionStatus, error) {
	if m.history == nil {
		return nil, ErrStorage
	}
	if token != "" {
		if _, err := m.CheckAccount(id, token, userID); err != nil {
			return nil, err
		}
	} else if _, err := m.ownedRecord(ctx, id, userID); err != nil {
		return nil, err
	}
	if err := m.checkPersistence(id, ""); err != nil {
		return nil, err
	}
	return m.history.ListExecutions(ctx, id, limit, offset)
}

func (m *Manager) checkPersistence(id, executionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	// A background write failure can outlive the runtime room. Keep history and
	// new admissions unavailable until recovery, rather than expose an orphaned
	// 'running' record as if it still had a worker after expiry.
	if m.storageErr != nil {
		return errors.Join(ErrStorage, m.storageErr)
	}
	if r := m.rooms[id]; r != nil && r.execution != nil && (executionID == "" || r.execution.Status.ID == executionID) {
		return r.execution.storageErr
	}
	return nil
}

func (m *Manager) CloseRoom(ctx context.Context, id, userID string) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return Record{}, ErrUnavailable
	}
	m.sweepLocked(m.now())
	r := m.rooms[id]
	if r == nil {
		value, err := m.ownedRecord(ctx, id, userID)
		if err != nil {
			return Record{}, err
		}
		if value.State == "open" {
			return Record{}, ErrUnavailable
		}
		return value, nil
	}
	if userID == "" || r.record.OwnerUserID != userID {
		return Record{}, ErrNotFound
	}
	if r.record.State != "open" {
		return copyRecord(r.record), nil
	}
	closed := m.now().UTC()
	if m.history != nil {
		if err := m.history.EndRoom(ctx, id, "closed", "owner_closed", closed); err != nil {
			return Record{}, errors.Join(ErrStorage, err)
		}
	}
	m.endRoomLocked(r, "closed", "owner_closed", closed)
	return copyRecord(r.record), nil
}

func (m *Manager) endRoomLocked(r *room, state, reason string, at time.Time) {
	notifyMessagesLocked(r)
	r.lastSource, _ = r.doc.Source()
	r.record.State, r.record.Reason, r.record.ClosedAt = state, reason, &at
	cancelExecution(r, reason)
	r.doc.Close()
	r.emptyAt = at
}

func copyRecord(record Record) Record {
	if record.ClosedAt != nil {
		at := *record.ClosedAt
		record.ClosedAt = &at
	}
	return record
}
