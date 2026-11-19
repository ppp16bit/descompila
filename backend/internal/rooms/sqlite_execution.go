package rooms

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/execution"
)

const standaloneRoomExecution = `EXISTS (SELECT 1 FROM room_records r WHERE r.id=room_executions.room_id AND r.class_id IS NULL)`

func (s *SQLiteStore) CreateExecution(ctx context.Context, roomID string, value RoomExecution) error {
	snapshot, err := json.Marshal(value.Snapshot)
	if err != nil {
		return err
	}
	status := value.Status
	result, err := s.db.ExecContext(ctx, `INSERT INTO room_executions
        (id,room_id,participant_id,participant_name,user_id,state,snapshot_json,created_at)
        SELECT ?,r.id,?,?,?,'running',?,? FROM room_records r WHERE r.id=? AND r.state='open' AND r.class_id IS NULL`,
		status.ID, status.ParticipantID, status.ParticipantName, nullable(status.UserID), string(snapshot), stamp(status.CreatedAt), roomID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return ErrForbidden
	}
	return err
}

// Result, diagnostics, ordered events and terminal status are committed together.
// A failed write leaves a running record for explicit recovery at next startup.
func (s *SQLiteStore) FinishExecution(ctx context.Context, roomID string, value RoomExecution) error {
	if value.Status.State != "finished" || value.Status.FinishedAt == nil {
		return errors.New("conclusão de execução inválida")
	}
	encoded, events, err := execution.EncodeResult(value.Result)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	changed, err := tx.ExecContext(ctx, `UPDATE room_executions SET state='finished',result_json=?,cancellation_reason=?,finished_at=?
		WHERE room_id=? AND id=? AND state='running' AND `+standaloneRoomExecution,
		string(encoded), value.Status.CancellationReason, stamp(*value.Status.FinishedAt), roomID, value.Status.ID)
	if err != nil {
		return err
	}
	count, err := changed.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrExecutionNotFound
	}
	for i, event := range events {
		if _, err := tx.ExecContext(ctx, `INSERT INTO room_execution_events (execution_id,position,payload_json) VALUES (?,?,?)`, value.Status.ID, i, string(event)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const statusColumns = `id,state,participant_id,participant_name,coalesce(user_id,''),created_at,finished_at,cancellation_reason`

func scanStatus(row interface{ Scan(...any) error }, extra ...any) (ExecutionStatus, error) {
	var status ExecutionStatus
	var created string
	var finished sql.NullString
	columns := []any{&status.ID, &status.State, &status.ParticipantID, &status.ParticipantName, &status.UserID, &created, &finished, &status.CancellationReason}
	err := row.Scan(append(columns, extra...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return ExecutionStatus{}, ErrExecutionNotFound
	}
	if err != nil {
		return ExecutionStatus{}, err
	}
	status.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return ExecutionStatus{}, err
	}
	if finished.Valid {
		at, err := time.Parse(time.RFC3339Nano, finished.String)
		if err != nil {
			return ExecutionStatus{}, err
		}
		status.FinishedAt = &at
	}
	return status, nil
}

func (s *SQLiteStore) GetExecution(ctx context.Context, roomID, executionID string) (RoomExecution, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return RoomExecution{}, err
	}
	defer tx.Rollback()
	var value RoomExecution
	var snapshot string
	var result sql.NullString
	value.Status, err = scanStatus(tx.QueryRowContext(ctx, `SELECT `+statusColumns+`,snapshot_json,result_json FROM room_executions
        WHERE room_id=? AND id=? AND `+standaloneRoomExecution, roomID, executionID), &snapshot, &result)
	if err != nil {
		return RoomExecution{}, err
	}
	if err := json.Unmarshal([]byte(snapshot), &value.Snapshot); err != nil {
		return RoomExecution{}, err
	}
	if result.Valid {
		rows, err := tx.QueryContext(ctx, `SELECT position,payload_json FROM room_execution_events WHERE execution_id=? ORDER BY position`, executionID)
		if err != nil {
			return RoomExecution{}, err
		}
		var events [][]byte
		for rows.Next() {
			var position int
			var event string
			if err := rows.Scan(&position, &event); err != nil {
				rows.Close()
				return RoomExecution{}, err
			}
			if position != len(events) {
				rows.Close()
				return RoomExecution{}, fmt.Errorf("sequência de eventos incompleta")
			}
			events = append(events, []byte(event))
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return RoomExecution{}, err
		}
		value.Result, err = execution.DecodeResult([]byte(result.String), events)
		if err != nil {
			return RoomExecution{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return RoomExecution{}, err
	}
	return value, nil
}

func (s *SQLiteStore) ListExecutions(ctx context.Context, roomID string, limit, offset int) ([]ExecutionStatus, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+statusColumns+` FROM room_executions
        WHERE room_id=? AND `+standaloneRoomExecution+` ORDER BY created_at DESC,id LIMIT ? OFFSET ?`, roomID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ExecutionStatus, 0)
	for rows.Next() {
		item, err := scanStatus(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
