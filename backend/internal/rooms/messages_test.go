package rooms

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/time/rate"
)

func TestMessagesManagerCanonicalIdentityNotificationsAndRate(t *testing.T) {
	m, _, _ := persistentManager(t)
	r, a, b := ownedRoom(t, m)
	empty, changed, err := m.ReadMessages(t.Context(), r.RoomID, b.ResumeToken, "", 0, 20, true)
	if err != nil || len(empty.Items) != 0 || changed == nil {
		t.Fatal(empty, err)
	}
	if _, _, err := m.SendMessage(t.Context(), r.RoomID, a.ResumeToken, "other", "message-client-01", "Falso"); !errors.Is(err, ErrAccount) {
		t.Fatal("account mismatch admitted", err)
	}
	value, duplicate, err := m.SendMessage(t.Context(), r.RoomID, a.ResumeToken, "owner", "message-client-01", "  Mensagem\n original  ")
	if err != nil || duplicate || value.ParticipantID != a.ParticipantID || value.UserID != "owner" || value.ParticipantName != "Responsável" {
		t.Fatal(value, duplicate, err)
	}
	waitSignal(t, changed)
	_, changed, err = m.ReadMessages(t.Context(), r.RoomID, b.ResumeToken, "owner", value.Sequence, 20, true)
	if err != nil {
		t.Fatal(err)
	}
	retry, duplicate, err := m.SendMessage(t.Context(), r.RoomID, a.ResumeToken, "owner", "message-client-01", value.Text)
	if err != nil || !duplicate || retry != value {
		t.Fatal(retry, duplicate, err)
	}
	select {
	case <-changed:
		t.Fatal("duplicate woke readers")
	default:
	}
	// Guest participation is not adopted even when called by a signed-in user.
	guest, _, err := m.SendMessage(t.Context(), r.RoomID, b.ResumeToken, "owner", "message-client-01", "Convidado real")
	if err != nil || guest.UserID != "" || guest.ParticipantID != b.ParticipantID {
		t.Fatal(guest, err)
	}
	waitSignal(t, changed)
	m.mu.Lock()
	limiter := m.rooms[r.RoomID].members[a.ParticipantID].messageRate
	configured := limiter.Limit() == 5 && limiter.Burst() == 10
	m.rooms[r.RoomID].members[a.ParticipantID].messageRate = rate.NewLimiter(0, 1)
	m.mu.Unlock()
	if !configured {
		t.Fatal("unexpected production send quota")
	}
	limited := false
	for i := 0; i < 2; i++ {
		_, _, err = m.SendMessage(t.Context(), r.RoomID, a.ResumeToken, "owner", fmt.Sprintf("message-client-%02d", i+2), "Mais uma")
		if errors.Is(err, ErrMessageRateLimit) {
			limited = true
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if !limited {
		t.Fatal("send burst was not bounded")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := m.SendMessage(ctx, r.RoomID, b.ResumeToken, "", "message-cancel-01", "Cancelada"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestMessagesManagerWaitQuotaReleaseAndRoomLifecycle(t *testing.T) {
	m, _, _ := persistentManager(t)
	r, a, b := ownedRoom(t, m)
	first, err := m.AcquireMessageWait(r.RoomID, a.ResumeToken, "owner")
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	second, err := m.AcquireMessageWait(r.RoomID, a.ResumeToken, "owner")
	if err != nil {
		t.Fatal(err)
	}
	defer second()
	if _, err := m.AcquireMessageWait(r.RoomID, a.ResumeToken, "owner"); !errors.Is(err, ErrMessageWaitLimit) {
		t.Fatal("overlapping waits were unbounded", err)
	}
	first()
	first()
	replacement, err := m.AcquireMessageWait(r.RoomID, a.ResumeToken, "owner")
	if err != nil {
		t.Fatal("release did not return quota", err)
	}
	defer replacement()
	// Global ceiling is independent of a participation's own quota.
	m.mu.Lock()
	saved := m.messageWaits
	m.messageWaits = 64
	m.mu.Unlock()
	if _, err := m.AcquireMessageWait(r.RoomID, b.ResumeToken, ""); !errors.Is(err, ErrMessageWaitLimit) {
		t.Fatal("global quota ignored", err)
	}
	m.mu.Lock()
	m.messageWaits = saved
	m.mu.Unlock()
	_, changed, err := m.ReadMessages(t.Context(), r.RoomID, b.ResumeToken, "", 0, 20, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Leave(r.RoomID, b.ResumeToken); err != nil {
		t.Fatal(err)
	}
	waitSignal(t, changed)
	if _, _, err := m.ReadMessages(t.Context(), r.RoomID, b.ResumeToken, "", 0, 20, true); !errors.Is(err, ErrCredential) {
		t.Fatal("left participation kept polling", err)
	}
	_, changed, err = m.ReadMessages(t.Context(), r.RoomID, a.ResumeToken, "owner", 0, 20, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.CloseRoom(t.Context(), r.RoomID, "owner"); err != nil {
		t.Fatal(err)
	}
	waitSignal(t, changed)
	if _, err := m.AcquireMessageWait(r.RoomID, a.ResumeToken, "owner"); !errors.Is(err, ErrClosed) {
		t.Fatal("closed room kept new waiters", err)
	}
	if _, _, err := m.ReadMessages(t.Context(), r.RoomID, "", "owner", 0, 20, true); !errors.Is(err, ErrMessageWait) {
		t.Fatal("owner history accepted live polling", err)
	}
}

type failingMessageStore struct{ MessageStore }

func (f failingMessageStore) AppendMessage(context.Context, string, Message) (Message, bool, error) {
	return Message{}, false, ErrStorage
}

func TestMessageFailureHasNoAckOrWakeAndTextValidation(t *testing.T) {
	m, _, _ := persistentManager(t)
	r, _, p := ownedRoom(t, m)
	_, changed, err := m.ReadMessages(t.Context(), r.RoomID, p.ResumeToken, "", 0, 20, true)
	if err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	m.messages = failingMessageStore{m.messages}
	m.mu.Unlock()
	if value, _, err := m.SendMessage(t.Context(), r.RoomID, p.ResumeToken, "", "message-client-01", "Não gravada"); !errors.Is(err, ErrStorage) || value.ID != "" {
		t.Fatal("failed write was acknowledged", value, err)
	}
	select {
	case <-changed:
		t.Fatal("failed write woke readers")
	default:
	}
	if err := ValidateMessage(strings.Repeat("x", 16), strings.Repeat("😀", 4000)); err != nil {
		t.Fatal("valid unicode boundary refused", err)
	}
	for _, value := range []string{"", "  \n\t", strings.Repeat("á", 4001), "a\x00b", "a\x1bb", "\xff"} {
		if err := ValidateMessage(strings.Repeat("x", 16), value); !errors.Is(err, ErrMessageText) {
			t.Fatal("invalid message accepted", value, err)
		}
	}
	for _, id := range []string{"", strings.Repeat("x", 15), strings.Repeat("x", 65), "invalid-client.01", strings.Repeat("á", 16)} {
		if err := ValidateMessage(id, "Texto"); !errors.Is(err, ErrMessageID) {
			t.Fatal("invalid id accepted", id, err)
		}
	}
	// These are literal plain text, never interpreted or normalized by the API.
	if err := ValidateMessage(strings.Repeat("x", 16), " <script>alert('x')</script>\n\r\t "); err != nil {
		t.Fatal(err)
	}
}
