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

type MessageStore interface {
	AppendMessage(context.Context, string, Message) (Message, bool, error)
	ListMessages(context.Context, string, uint64, int) (MessagePage, error)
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

func (m *Manager) messageMemberLocked(id, token, userID string, live bool) (*room, *member, error) {
	_, p, err := m.credentialLocked(id, token)
	if err != nil {
		return nil, nil, err
	}
	if p.userID != "" && p.userID != userID {
		return nil, nil, ErrAccount
	}
	if live {
		return m.authorizedLocked(id, token)
	}
	return m.credentialLocked(id, token)
}

// SendMessage confirms durable storage before notifying long-poll readers. The
// same participation + clientMessageId can safely retry an uncertain HTTP ack.
func (m *Manager) SendMessage(ctx context.Context, id, token, userID, clientID, text string) (Message, bool, error) {
	if err := ValidateMessage(clientID, text); err != nil {
		return Message{}, false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, p, err := m.messageMemberLocked(id, token, userID, true)
	if err != nil {
		return Message{}, false, err
	}
	if m.messages == nil || m.storageErr != nil {
		return Message{}, false, ErrStorage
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
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	value, duplicate, err := m.messages.AppendMessage(writeCtx, id, Message{ParticipantID: p.id, ParticipantName: p.name, UserID: p.userID, ClientMessageID: clientID, Text: text})
	if err != nil {
		return Message{}, false, err
	}
	if !duplicate {
		notifyMessagesLocked(r)
	}
	return value, duplicate, nil
}

// ReadMessages captures the notification channel under the same manager lock
// as authorization and sends. A commit between the query and wait cannot lose
// its wake-up. Callers recheck authorization before returning data to clients.
func (m *Manager) ReadMessages(ctx context.Context, id, token, userID string, after uint64, limit int, live bool) (MessagePage, <-chan struct{}, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if m.messages == nil {
		return MessagePage{}, nil, ErrStorage
	}
	if token == "" {
		if live {
			return MessagePage{}, nil, ErrMessageWait
		}
		if _, err := m.ownedRecord(ctx, id, userID); err != nil {
			return MessagePage{}, nil, err
		}
		if err := m.checkPersistence(id, ""); err != nil {
			return MessagePage{}, nil, err
		}
		page, err := m.messages.ListMessages(ctx, id, after, limit)
		return page, nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, _, err := m.messageMemberLocked(id, token, userID, live)
	if err != nil {
		return MessagePage{}, nil, err
	}
	if m.storageErr != nil {
		return MessagePage{}, nil, ErrStorage
	}
	page, err := m.messages.ListMessages(ctx, id, after, limit)
	return page, r.messagesChanged, err
}

// At most two overlapping polls per participation allow reconnection without
// accumulating abandoned requests. The caller owns release, even on errors.
func (m *Manager) AcquireMessageWait(id, token, userID string) (func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	_, p, err := m.messageMemberLocked(id, token, userID, true)
	if err != nil {
		return nil, err
	}
	if m.messages == nil || m.storageErr != nil {
		return nil, ErrStorage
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
