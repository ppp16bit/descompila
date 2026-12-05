package rooms

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func testManager(t *testing.T) (*Manager, *time.Time) {
	t.Helper()
	now := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	m := newManager(func() time.Time { return now })
	t.Cleanup(m.Stop)
	return m, &now
}
func membership(t *testing.T, m *Manager) (Identity, Membership) {
	t.Helper()
	r, err := m.Create()
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Join(r.AccessCode, "  Ana  ")
	if err != nil {
		t.Fatal(err)
	}
	return r, p
}

func TestMembershipAndConnectionReplacement(t *testing.T) {
	m, _ := testManager(t)
	r, p := membership(t, m)
	other, err := m.Join(r.AccessCode, "Ana")
	if err != nil || other.ParticipantID == p.ParticipantID || other.ResumeToken == p.ResumeToken {
		t.Fatalf("other=%+v err=%v", other, err)
	}
	first, err := m.Connect(r.RoomID, p.ResumeToken, 101)
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.Connect(r.RoomID, p.ResumeToken, 101)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-first.Peer.Done:
	default:
		t.Fatal("old connection not stopped")
	}
	m.Release(first)
	state, err := m.GetWorkspace(r.RoomID, p.ResumeToken, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range state.Room.Participants {
		if v.ID == p.ParticipantID && (!v.Connected || v.ConnectionID != second.ID) {
			t.Fatalf("late close removed replacement: %+v", v)
		}
	}
	if err := m.Leave(r.RoomID, p.ResumeToken); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Connect(r.RoomID, p.ResumeToken, 101); !errors.Is(err, ErrCredential) {
		t.Fatalf("left token accepted: %v", err)
	}
	m.Release(second)
	if _, err := m.GetWorkspace(r.RoomID, other.ResumeToken, ""); err != nil {
		t.Fatalf("leaving closed room: %v", err)
	}
}

func TestExpirationAndResumeDeadline(t *testing.T) {
	m, now := testManager(t)
	r, p := membership(t, m)
	c, err := m.Connect(r.RoomID, p.ResumeToken, 42)
	if err != nil {
		t.Fatal(err)
	}
	m.Release(c)
	*now = now.Add(ResumeTTL - time.Second)
	c, err = m.Connect(r.RoomID, p.ResumeToken, 42)
	if err != nil {
		t.Fatal(err)
	}
	m.Release(c)
	*now = now.Add(ResumeTTL)
	m.sweep()
	if _, err := m.GetWorkspace(r.RoomID, p.ResumeToken, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("last participation expired but room remained: %v", err)
	}
	if _, err := m.Join(r.AccessCode, "Bia"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired code=%v", err)
	}
	if _, err := m.Connect(r.RoomID, p.ResumeToken, 42); !errors.Is(err, ErrNotFound) {
		t.Fatalf("resurrected room=%v", err)
	}
}

func TestJoiningResetsEmptyDeadlineAndActiveRoomDoesNotExpire(t *testing.T) {
	m, now := testManager(t)
	r, err := m.Create()
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(EmptyTTL - time.Second)
	p, err := m.Join(r.AccessCode, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(2 * time.Second)
	if _, err := m.GetWorkspace(r.RoomID, p.ResumeToken, ""); err != nil {
		t.Fatalf("join did not reset empty deadline: %v", err)
	}
	c, err := m.Connect(r.RoomID, p.ResumeToken, 13)
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(EmptyTTL * 2)
	m.sweep()
	if _, err := m.GetWorkspace(r.RoomID, p.ResumeToken, ""); err != nil {
		t.Fatal(err)
	}
	m.Release(c)
}

func TestQuotasNamesAndRoomBoundCredentials(t *testing.T) {
	m, _ := testManager(t)
	r, p := membership(t, m)
	for i := 1; i < MaxParticipants; i++ {
		if _, err := m.Join(r.AccessCode, "Ana"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.Join(r.AccessCode, "Bia"); !errors.Is(err, ErrLimit) {
		t.Fatalf("member limit=%v", err)
	}
	r2, err := m.Create()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Connect(r2.RoomID, p.ResumeToken, 1); !errors.Is(err, ErrCredential) {
		t.Fatalf("cross-room token=%v", err)
	}
	if _, err := m.Join("unknown", "Ana"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown=%v", err)
	}
	for _, name := range []string{" ", strings.Repeat("á", 101)} {
		if _, err := m.Join(r2.AccessCode, name); !errors.Is(err, ErrName) {
			t.Fatalf("name=%v", err)
		}
	}
	for i := 2; i < MaxRooms; i++ {
		if _, err := m.Create(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.Create(); !errors.Is(err, ErrLimit) {
		t.Fatalf("room limit=%v", err)
	}
}

func TestShutdownRefusesAdmissionsAndClosesPeers(t *testing.T) {
	m := NewManager()
	r, p := membership(t, m)
	c, err := m.Connect(r.RoomID, p.ResumeToken, 100)
	if err != nil {
		t.Fatal(err)
	}
	m.Stop()
	select {
	case <-c.Peer.Done:
	default:
		t.Fatal("peer not stopped")
	}
	if _, err := m.Create(); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if _, err := m.Connect(r.RoomID, p.ResumeToken, 100); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	m.Release(c)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestConnectionQuotaCountsRetiringSockets(t *testing.T) {
	m, _ := testManager(t)
	var connections []*Connection
	var saved Membership
	for group := 0; group < 2; group++ {
		r, err := m.Create()
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < MaxParticipants; i++ {
			p, err := m.Join(r.AccessCode, "Ana")
			if err != nil {
				t.Fatal(err)
			}
			c, err := m.Connect(r.RoomID, p.ResumeToken, uint64(100+group*10+i))
			if err != nil {
				t.Fatal(err)
			}
			connections = append(connections, c)
			saved = p
		}
	}
	if _, err := m.Connect(saved.RoomID, saved.ResumeToken, 999); !errors.Is(err, ErrLimit) {
		t.Fatalf("connection quota=%v", err)
	}
	connections[0].Peer.Stop()
	if _, err := m.Connect(saved.RoomID, saved.ResumeToken, 999); !errors.Is(err, ErrLimit) {
		t.Fatalf("retiring connection not counted: %v", err)
	}
	for _, c := range connections {
		m.Release(c)
	}
}
