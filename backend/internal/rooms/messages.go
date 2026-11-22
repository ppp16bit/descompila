package rooms

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/time/rate"
)

const (
	MaxMessageCharacters = 4000
	MaxMessageTextBytes  = 16 << 10
	MaxRoomMessages      = 10000
	MaxRoomMessageBytes  = 2 << 20
)

var (
	ErrMessageText      = errors.New("invalid message text")
	ErrMessageID        = errors.New("invalid client message id")
	ErrMessageConflict  = errors.New("client message id already used for different content")
	ErrMessageLimit     = errors.New("room message retention limit reached")
	ErrMessageCursor    = errors.New("invalid message cursor or page size")
	ErrMessageRateLimit = errors.New("message send rate exceeded")
	ErrMessageWait      = errors.New("waiting requires a live participation")
	ErrMessageWaitLimit = errors.New("message wait quota exceeded")
)

// Message contains only server identity plus the client idempotency key and
// plain text. Name is an immutable participation snapshot; role is not inferred.
type Message struct {
	ID, RoomID, ParticipantID, ParticipantName, UserID, ClientMessageID, Text string
	Sequence                                                                  uint64
	CreatedAt                                                                 time.Time
}

type MessagePage struct {
	Items     []Message
	NextAfter uint64
	HasMore   bool
}

type messageKey struct {
	participantID string
	clientID      string
}

func ValidateMessage(clientID, value string) error {
	if len(clientID) < 16 || len(clientID) > 64 {
		return ErrMessageID
	}
	for _, c := range clientID {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return ErrMessageID
		}
	}
	if !utf8.ValidString(value) || len(value) > MaxMessageTextBytes || utf8.RuneCountInString(value) > MaxMessageCharacters || strings.TrimSpace(value) == "" {
		return ErrMessageText
	}
	for _, c := range value {
		if unicode.IsControl(c) && c != '\n' && c != '\r' && c != '\t' {
			return ErrMessageText
		}
	}
	return nil
}

func (m *Manager) liveMessageMemberLocked(id, token, userID string) (*room, *member, error) {
	r, p, err := m.accountMemberLocked(id, token, userID)
	if err != nil {
		return nil, nil, err
	}
	if r.record.State != "open" {
		return nil, nil, ErrClosed
	}
	return r, p, nil
}

// The same participation and client message ID can retry an uncertain reply.
func (m *Manager) SendMessage(ctx context.Context, id, token, userID, clientID, text string) (Message, bool, error) {
	if err := ValidateMessage(clientID, text); err != nil {
		return Message{}, false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, p, err := m.liveMessageMemberLocked(id, token, userID)
	if err != nil {
		return Message{}, false, err
	}
	if err := ctx.Err(); err != nil {
		return Message{}, false, err
	}
	if p.messageRate == nil {
		p.messageRate = rate.NewLimiter(5, 10)
	}
	if !p.messageRate.Allow() {
		return Message{}, false, ErrMessageRateLimit
	}
	key := messageKey{participantID: p.id, clientID: clientID}
	if index, exists := r.messageIDs[key]; exists {
		existing := r.messages[index]
		if existing.Text != text {
			return Message{}, false, ErrMessageConflict
		}
		return existing, true, nil
	}
	if len(r.messages) >= MaxRoomMessages || r.messageBytes+len(text) > MaxRoomMessageBytes {
		return Message{}, false, ErrMessageLimit
	}
	messageID, err := randomID(16)
	if err != nil {
		return Message{}, false, err
	}
	value := Message{ID: messageID, RoomID: id, ParticipantID: p.id, ParticipantName: p.name, UserID: p.userID,
		ClientMessageID: clientID, Text: text, Sequence: uint64(len(r.messages) + 1), CreatedAt: m.now().UTC()}
	if r.messageIDs == nil {
		r.messageIDs = make(map[messageKey]int)
	}
	r.messageIDs[key] = len(r.messages)
	r.messages = append(r.messages, value)
	r.messageBytes += len(text)
	notifyMessagesLocked(r)
	return value, false, nil
}

// Capture the page and its notification channel under the same lock as sends.
func (m *Manager) ReadMessages(ctx context.Context, id, token, userID string, after uint64, limit int, live bool) (MessagePage, <-chan struct{}, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	if err := ctx.Err(); err != nil {
		return MessagePage{}, nil, err
	}
	var r *room
	var err error
	if live {
		if token == "" {
			return MessagePage{}, nil, ErrMessageWait
		}
		r, _, err = m.liveMessageMemberLocked(id, token, userID)
	} else {
		r, err = m.roomHistoryLocked(id, token, userID)
	}
	if err != nil {
		return MessagePage{}, nil, err
	}
	if after > uint64(len(r.messages)) || limit < 1 || limit > 100 {
		return MessagePage{}, nil, ErrMessageCursor
	}
	end := min(int(after)+limit, len(r.messages))
	items := append([]Message{}, r.messages[int(after):end]...)
	return MessagePage{Items: items, NextAfter: uint64(end), HasMore: end < len(r.messages)}, r.messagesChanged, nil
}

// At most two overlapping polls per participation allow reconnection without
// accumulating abandoned requests. The caller owns release, even on errors.
func (m *Manager) AcquireMessageWait(id, token, userID string) (func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	_, p, err := m.liveMessageMemberLocked(id, token, userID)
	if err != nil {
		return nil, err
	}
	if m.messageWaits >= 64 || p.messageWaits >= 2 {
		return nil, ErrMessageWaitLimit
	}
	m.messageWaits++
	p.messageWaits++
	var once sync.Once
	return func() { once.Do(func() { m.mu.Lock(); defer m.mu.Unlock(); m.messageWaits--; p.messageWaits-- }) }, nil
}

func notifyMessagesLocked(r *room) {
	if r.messagesChanged != nil {
		close(r.messagesChanged)
	}
	r.messagesChanged = make(chan struct{})
}
