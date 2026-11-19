package rooms

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/database"
)

func chatRecord(t *testing.T, store *SQLiteStore, id string) Record {
	t.Helper()
	record := Record{ID: id, InstanceID: id + "-instance", CreatedAt: time.Now().UTC()}
	if err := store.CreateRoom(t.Context(), record); err != nil {
		t.Fatal(err)
	}
	return record
}

func chatMessage(index int) Message {
	return Message{ParticipantID: "participant", ParticipantName: "Nome original", ClientMessageID: fmt.Sprintf("client-message-%04d", index), Text: fmt.Sprintf("Mensagem %d", index)}
}

func TestMessageSQLiteCanonicalIdentityDedupAndCursorSurviveReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.db")
	db, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	store := NewSQLite(db)
	room := chatRecord(t, store, "r")
	chatRecord(t, store, "other")
	before := time.Now().UTC()
	input := chatMessage(1)
	input.ID, input.RoomID, input.Sequence, input.CreatedAt = "client-id", "other", 9000, time.Unix(1, 0)
	input.Text = "  Olá á <3\n\tsegunda linha  "
	first, duplicate, err := store.AppendMessage(t.Context(), room.ID, input)
	if err != nil || duplicate || len(first.ID) != 32 || first.ID == input.ID || first.RoomID != room.ID || first.Sequence != 1 || first.CreatedAt.Before(before) || first.Text != input.Text || first.ParticipantName != input.ParticipantName {
		t.Fatal(first, duplicate, err)
	}
	input.ParticipantName = "Nome posterior"
	again, duplicate, err := store.AppendMessage(t.Context(), room.ID, input)
	if err != nil || !duplicate || !reflect.DeepEqual(first, again) {
		t.Fatal("retry changed server fields", again, duplicate, err)
	}
	input.Text = "Conteúdo diferente"
	if _, _, err := store.AppendMessage(t.Context(), room.ID, input); !errors.Is(err, ErrMessageConflict) {
		t.Fatal("reused id overwrote original", err)
	}
	input.ParticipantID = "another-participant"
	second, duplicate, err := store.AppendMessage(t.Context(), room.ID, input)
	if err != nil || duplicate || second.Sequence != 2 {
		t.Fatal("key was not scoped to participant", second, duplicate, err)
	}
	third, _, err := store.AppendMessage(t.Context(), room.ID, chatMessage(3))
	if err != nil || third.Sequence != 3 {
		t.Fatal(third, err)
	}
	page, err := store.ListMessages(t.Context(), room.ID, 0, 2)
	if err != nil || len(page.Items) != 2 || page.NextAfter != 2 || !page.HasMore || !reflect.DeepEqual(page.Items[0], first) || !reflect.DeepEqual(page.Items[1], second) {
		t.Fatal(page, err)
	}
	last, err := store.ListMessages(t.Context(), room.ID, page.NextAfter, 2)
	if err != nil || len(last.Items) != 1 || last.NextAfter != 3 || last.HasMore || !reflect.DeepEqual(last.Items[0], third) {
		t.Fatal(last, err)
	}
	empty, err := store.ListMessages(t.Context(), room.ID, 3, 2)
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.NextAfter != 3 || empty.HasMore {
		t.Fatal(empty, err)
	}
	for _, cursor := range []uint64{4, math.MaxUint64} {
		if _, err := store.ListMessages(t.Context(), room.ID, cursor, 2); !errors.Is(err, ErrMessageCursor) {
			t.Fatal("future cursor accepted", cursor, err)
		}
	}
	if _, err := store.ListMessages(t.Context(), "other", 1, 2); !errors.Is(err, ErrMessageCursor) {
		t.Fatal("cursor from another room accepted", err)
	}
	if _, err := store.ListMessages(t.Context(), "missing", 0, 2); !errors.Is(err, ErrNotFound) {
		t.Fatal("missing room became empty chat", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store = NewSQLite(db)
	if err := store.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	read, err := store.ListMessages(t.Context(), room.ID, 0, 100)
	if err != nil || !reflect.DeepEqual(read.Items, []Message{first, second, third}) || read.NextAfter != 3 || read.HasMore {
		t.Fatal("reopen changed messages", read, err)
	}
	input.ParticipantID, input.Text = first.ParticipantID, first.Text
	if _, _, err := store.AppendMessage(t.Context(), room.ID, input); !errors.Is(err, ErrClosed) {
		t.Fatal("retry bypassed closure after restart", err)
	}
}

func TestMessageSQLiteConcurrentDedupAndStableSequence(t *testing.T) {
	_, store := historyDB(t)
	chatRecord(t, store, "r")
	const clients = 24
	var wg sync.WaitGroup
	type response struct {
		message Message
		dup     bool
		err     error
	}
	results := make(chan response, clients)
	start := make(chan struct{})
	for i := 0; i < clients; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			message, dup, err := store.AppendMessage(t.Context(), "r", chatMessage(1))
			results <- response{message, dup, err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	created := 0
	var canonical Message
	for result := range results {
		if result.err != nil || result.message.Sequence != 1 {
			t.Fatal(result)
		}
		if !result.dup {
			created++
		}
		if canonical.ID == "" {
			canonical = result.message
		} else if !reflect.DeepEqual(canonical, result.message) {
			t.Fatal("duplicate returned a different canonical message")
		}
	}
	if created != 1 {
		t.Fatal("duplicate deliveries created rows", created)
	}
	errorsCh := make(chan error, clients)
	for i := 2; i < clients+2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _, err := store.AppendMessage(t.Context(), "r", chatMessage(i))
			errorsCh <- err
		}(i)
	}
	wg.Wait()
	close(errorsCh)
	for err := range errorsCh {
		if err != nil {
			t.Fatal(err)
		}
	}
	page, err := store.ListMessages(t.Context(), "r", 0, 100)
	if err != nil || len(page.Items) != clients+1 {
		t.Fatal(page, err)
	}
	ids := map[string]bool{}
	for i, item := range page.Items {
		if item.Sequence != uint64(i+1) || ids[item.ID] {
			t.Fatal("sequence gap or repeated server id", item)
		}
		ids[item.ID] = true
	}
}

func TestMessageSQLiteLimitsAndFailedWritesDoNotConsumeSequence(t *testing.T) {
	db, store := historyDB(t)
	chatRecord(t, store, "r")
	for _, text := range []string{"", "  \n\t", "\xff", "nulo\x00", strings.Repeat("é", 4001), strings.Repeat("a", 16385)} {
		input := chatMessage(1)
		input.Text = text
		if _, _, err := store.AppendMessage(t.Context(), "r", input); !errors.Is(err, ErrMessageText) {
			t.Fatal("invalid content accepted", err)
		}
	}
	for _, id := range []string{"", "short", strings.Repeat("a", 65), "client message id", "client-message-áá"} {
		input := chatMessage(1)
		input.ClientMessageID = id
		if _, _, err := store.AppendMessage(t.Context(), "r", input); !errors.Is(err, ErrMessageID) {
			t.Fatal("invalid client id accepted", id, err)
		}
	}
	input := chatMessage(1)
	input.UserID = "missing"
	if _, _, err := store.AppendMessage(t.Context(), "r", input); err == nil {
		t.Fatal("missing author foreign key accepted")
	}
	if _, err := db.SQL().Exec(`CREATE TRIGGER fail_message BEFORE INSERT ON room_messages BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	input.UserID = "owner"
	if _, _, err := store.AppendMessage(t.Context(), "r", input); err == nil {
		t.Fatal("failed insert acknowledged")
	}
	if _, err := db.SQL().Exec("DROP TRIGGER fail_message"); err != nil {
		t.Fatal(err)
	}
	input.Text = strings.Repeat("😀", 4000)
	first, _, err := store.AppendMessage(t.Context(), "r", input)
	if err != nil || first.Sequence != 1 || first.Text != input.Text {
		t.Fatal("failed write consumed sequence or maximum content rejected", first, err)
	}
	// Seed this test-only room to its retention cap in one transaction.
	if _, err := db.SQL().Exec(`WITH RECURSIVE n(i) AS (VALUES(2) UNION ALL SELECT i+1 FROM n WHERE i<10000)
        INSERT INTO room_messages (id,room_id,sequence,participant_id,participant_name,client_message_id,text,created_at)
        SELECT 'seed-'||i,'r',i,'seed','Seed',printf('seed-message-%06d',i),'Conteúdo','2026-01-01T00:00:00.000000000Z' FROM n`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AppendMessage(t.Context(), "r", chatMessage(2)); !errors.Is(err, ErrMessageLimit) {
		t.Fatal("room cap ignored", err)
	}
	read, duplicate, err := store.AppendMessage(t.Context(), "r", input)
	if err != nil || !duplicate || read.ID != first.ID {
		t.Fatal("cap blocked idempotent ack", read, duplicate, err)
	}
	page, err := store.ListMessages(t.Context(), "r", 9999, 100)
	if err != nil || len(page.Items) != 1 || page.NextAfter != 10000 || page.HasMore {
		t.Fatal(page, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := store.AppendMessage(ctx, "r", chatMessage(3)); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled append ignored context", err)
	}
	if _, err := store.ListMessages(ctx, "r", 0, 100); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled read ignored context", err)
	}
}
