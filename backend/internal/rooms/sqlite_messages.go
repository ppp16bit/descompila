package rooms

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const messageColumns = `id,room_id,sequence,participant_id,participant_name,coalesce(user_id,''),client_message_id,text,created_at`

func scanMessage(row interface{ Scan(...any) error }) (Message, error) {
	var message Message
	var created string
	if err := row.Scan(&message.ID, &message.RoomID, &message.Sequence, &message.ParticipantID, &message.ParticipantName,
		&message.UserID, &message.ClientMessageID, &message.Text, &created); err != nil {
		return Message{}, err
	}
	var err error
	message.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	return message, err
}

func validateStoredMessage(message Message) error {
	if err := ValidateMessage(message.ClientMessageID, message.Text); err != nil {
		return err
	}
	if message.ParticipantID == "" || message.ParticipantName == "" {
		return ErrCredential
	}
	return nil
}

// Check room state in the same transaction as deduplication and insertion.
func authorizeMessageWrite(ctx context.Context, tx *sql.Tx, roomID string) error {
	var state string
	err := tx.QueryRowContext(ctx, `SELECT state FROM room_records WHERE id=? AND class_id IS NULL`, roomID).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if state != "open" {
		return ErrClosed
	}
	return nil
}

// AppendMessage assigns a server ID, sequence and timestamp only after checking
// current policy. Its acknowledgement is returned only after Commit succeeds.
func (s *SQLiteStore) AppendMessage(ctx context.Context, roomID string, message Message) (stored Message, duplicate bool, err error) {
	defer func() { err = messageStorageError(err) }()
	if err := validateStoredMessage(message); err != nil {
		return Message{}, false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, false, err
	}
	defer tx.Rollback()
	if err := authorizeMessageWrite(ctx, tx, roomID); err != nil {
		return Message{}, false, err
	}
	existing, err := scanMessage(tx.QueryRowContext(ctx, `SELECT `+messageColumns+` FROM room_messages
        WHERE room_id=? AND participant_id=? AND client_message_id=?`, roomID, message.ParticipantID, message.ClientMessageID))
	if err == nil {
		if existing.UserID != message.UserID {
			return Message{}, false, ErrForbidden
		}
		if existing.Text != message.Text {
			return Message{}, false, ErrMessageConflict
		}
		if err := tx.Commit(); err != nil {
			return Message{}, false, err
		}
		return existing, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Message{}, false, err
	}
	var count, last int
	if err := tx.QueryRowContext(ctx, `SELECT count(*),coalesce(max(sequence),0) FROM room_messages WHERE room_id=?`, roomID).Scan(&count, &last); err != nil {
		return Message{}, false, err
	}
	if count >= MaxRoomMessages || last >= MaxRoomMessages {
		return Message{}, false, ErrMessageLimit
	}
	message.ID, err = randomID(16)
	if err != nil {
		return Message{}, false, err
	}
	message.RoomID, message.Sequence, message.CreatedAt = roomID, uint64(last+1), time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `INSERT INTO room_messages
        (id,room_id,sequence,participant_id,participant_name,user_id,client_message_id,text,created_at)
        VALUES (?,?,?,?,?,?,?,?,?)`, message.ID, message.RoomID, message.Sequence, message.ParticipantID, message.ParticipantName,
		nullable(message.UserID), message.ClientMessageID, message.Text, stamp(message.CreatedAt)); err != nil {
		return Message{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Message{}, false, err
	}
	return message, false, nil
}

// ListMessages uses an exclusive cursor within one room. A read transaction
// keeps the cursor check and fetched page on the same committed snapshot.
// Identity/participation authorization belongs to the manager before this call.
func (s *SQLiteStore) ListMessages(ctx context.Context, roomID string, after uint64, limit int) (result MessagePage, err error) {
	defer func() { err = messageStorageError(err) }()
	if limit < 1 || limit > 100 {
		return MessagePage{}, ErrMessageCursor
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return MessagePage{}, err
	}
	defer tx.Rollback()
	var last uint64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT max(sequence) FROM room_messages m WHERE m.room_id=r.id),0)
		FROM room_records r WHERE r.id=? AND r.class_id IS NULL`, roomID).Scan(&last); errors.Is(err, sql.ErrNoRows) {
		return MessagePage{}, ErrNotFound
	} else if err != nil {
		return MessagePage{}, err
	}
	if after > last {
		return MessagePage{}, ErrMessageCursor
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+messageColumns+` FROM room_messages WHERE room_id=? AND sequence>? ORDER BY sequence ASC LIMIT ?`, roomID, after, limit+1)
	if err != nil {
		return MessagePage{}, err
	}
	page := MessagePage{Items: make([]Message, 0), NextAfter: after}
	for rows.Next() {
		message, err := scanMessage(rows)
		if err != nil {
			rows.Close()
			return MessagePage{}, err
		}
		page.Items = append(page.Items, message)
	}
	err = rows.Err()
	if closeErr := rows.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return MessagePage{}, err
	}
	if len(page.Items) > limit {
		page.Items, page.HasMore = page.Items[:limit], true
	}
	if len(page.Items) > 0 {
		page.NextAfter = page.Items[len(page.Items)-1].Sequence
	}
	if err := tx.Commit(); err != nil {
		return MessagePage{}, err
	}
	return page, nil
}

func messageStorageError(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{ErrStorage, ErrNotFound, ErrClosed, ErrForbidden, ErrCredential, ErrMessageText, ErrMessageID, ErrMessageConflict, ErrMessageLimit, ErrMessageCursor} {
		if errors.Is(err, known) {
			return err
		}
	}
	return errors.Join(ErrStorage, err)
}
