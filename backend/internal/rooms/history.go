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
	ErrClosed = errors.New("room closed")
	ErrTitle  = errors.New("invalid room title")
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

func validateTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if !utf8.ValidString(title) || utf8.RuneCountInString(title) > 100 || strings.ContainsFunc(title, unicode.IsControl) {
		return "", ErrTitle
	}
	return title, nil
}

func (m *Manager) ownedRoomLocked(id, userID string) (*room, error) {
	if m.stopped {
		return nil, ErrUnavailable
	}
	r := m.rooms[id]
	if r == nil || userID == "" || r.record.OwnerUserID != userID {
		return nil, ErrNotFound
	}
	return r, nil
}

func (m *Manager) roomHistoryLocked(id, token, userID string) (*room, error) {
	if token != "" {
		r, _, err := m.accountMemberLocked(id, token, userID)
		return r, err
	}
	return m.ownedRoomLocked(id, userID)
}

func (m *Manager) ExecutionHistory(ctx context.Context, id, token, userID string, limit, offset int) ([]ExecutionStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r, err := m.roomHistoryLocked(id, token, userID)
	if err != nil {
		return nil, err
	}
	items := make([]ExecutionStatus, 0)
	if r.execution == nil || offset > len(r.pastExecutions) {
		return items, nil
	}
	if offset == 0 {
		items = append(items, copyStatus(r.execution.Status))
	}
	for index := len(r.pastExecutions) - max(1, offset); index >= 0 && len(items) < limit; index-- {
		items = append(items, copyStatus(r.pastExecutions[index].Status))
	}
	return items, nil
}

func (m *Manager) CloseRoom(ctx context.Context, id, userID string) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	r, err := m.ownedRoomLocked(id, userID)
	if err != nil {
		return Record{}, err
	}
	if r.record.State != "open" {
		return copyRecord(r.record), nil
	}
	closed := m.now().UTC()
	m.endRoomLocked(r, closed)
	if len(r.members) == 0 {
		m.discardLocked(r, "owner_closed")
	}
	return copyRecord(r.record), nil
}

func (m *Manager) endRoomLocked(r *room, at time.Time) {
	m.releaseRoomAttachments(r)
	closeVoiceCall(r)
	notifyMessagesLocked(r)
	r.lastSource, _ = r.doc.Source()
	r.record.State, r.record.Reason, r.record.ClosedAt = "closed", "owner_closed", &at
	cancelExecution(r, "owner_closed")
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
