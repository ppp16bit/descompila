package rooms

import (
	"context"
	"errors"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/execution"
)

func TestAccountParticipationRemainsDistinctFromGuestWithSameName(t *testing.T) {
	m, _ := testManager(t)
	r, err := m.Create()
	if err != nil {
		t.Fatal(err)
	}
	guest, err := m.Join(r.AccessCode, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	account, err := m.JoinAccount(r.AccessCode, "account-ana", "Ana", "ana-session", nil)
	if err != nil || account.UserID != "account-ana" || account.ParticipantID == guest.ParticipantID {
		t.Fatal(account, err)
	}
	invalidSession := errors.New("session ended before admission")
	_, err = m.JoinAccount(r.AccessCode, account.UserID, "Ana", "ended-session", func() error { return invalidSession })
	if !errors.Is(err, invalidSession) {
		t.Fatal("invalid session was admitted", err)
	}
	m.LeaveSession("ended-session")
	for _, userID := range []string{"", "another-account"} {
		if _, err := m.CheckAccount(r.RoomID, account.ResumeToken, userID); !errors.Is(err, ErrAccount) {
			t.Fatal(userID, err)
		}
		if bound, err := m.CheckAccount(r.RoomID, guest.ResumeToken, userID); err != nil || bound {
			t.Fatal("guest was adopted", bound, err)
		}
	}
	if bound, err := m.CheckAccount(r.RoomID, account.ResumeToken, account.UserID); err != nil || !bound {
		t.Fatal(bound, err)
	}
	connection, err := m.Connect(r.RoomID, account.ResumeToken, 123)
	if err != nil {
		t.Fatal(err)
	}
	m.Release(connection)
	reconnected, err := m.Connect(r.RoomID, account.ResumeToken, 123)
	if err != nil {
		t.Fatal(err)
	}
	m.Release(reconnected)
	state, err := m.GetWorkspace(r.RoomID, guest.ResumeToken, "")
	if err != nil || len(state.Room.Participants) != 2 {
		t.Fatal(state, err)
	}
	for _, participant := range state.Room.Participants {
		if participant.ID == guest.ParticipantID && participant.UserID != "" {
			t.Fatal("matching name attributed guest")
		}
		if participant.ID == account.ParticipantID && participant.UserID != account.UserID {
			t.Fatal("reconnect changed account")
		}
	}
	if err := m.Leave(r.RoomID, account.ResumeToken); err != nil {
		t.Fatal(err)
	}
	if _, err := m.CheckAccount(r.RoomID, account.ResumeToken, account.UserID); !errors.Is(err, ErrCredential) {
		t.Fatal(err)
	}
}

func TestSharedExecutionCapturesAccountAttribution(t *testing.T) {
	m, _ := testManager(t)
	r, err := m.Create()
	if err != nil {
		t.Fatal(err)
	}
	member, err := m.JoinAccount(r.AccessCode, "ana", "Ana", "ana-session", nil)
	if err != nil {
		t.Fatal(err)
	}
	guest, err := m.Join(r.AccessCode, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	status, err := m.StartExecution(r.RoomID, member.ResumeToken, "", 0, func(context.Context, string, []string) execution.Result { return execution.Result{Output: "common\n"} })
	if err != nil || status.UserID != "ana" || status.ParticipantName != "Ana" {
		t.Fatal(status, err)
	}
	waitExecution(t, m, r.RoomID)
	if err := m.Leave(r.RoomID, member.ResumeToken); err != nil {
		t.Fatal(err)
	}
	result, err := m.GetExecution(r.RoomID, guest.ResumeToken, status.ID)
	if err != nil || result.Status.UserID != "ana" || result.Result.Output != "common\n" {
		t.Fatal(result, err)
	}
	result.Status.UserID = "mutated"
	again, err := m.GetExecution(r.RoomID, guest.ResumeToken, status.ID)
	if err != nil || again.Status.UserID != "ana" {
		t.Fatal(again, err)
	}
	next, err := m.StartExecution(r.RoomID, guest.ResumeToken, "", 0, func(context.Context, string, []string) execution.Result { return execution.Result{} })
	if err != nil || next.UserID != "" {
		t.Fatal("guest execution acquired account", next, err)
	}
	waitExecution(t, m, r.RoomID)
}
