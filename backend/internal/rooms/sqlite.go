package rooms

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/database"
)

type SQLiteStore struct{ db *sql.DB }

func NewSQLite(db *database.SQLite) *SQLiteStore { return &SQLiteStore{db: db.SQL()} }

func stamp(at time.Time) string { return at.UTC().Format("2006-01-02T15:04:05.000000000Z") }
func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func (s *SQLiteStore) CreateRoom(ctx context.Context, record Record) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO room_records
        (id,instance_id,title,owner_user_id,state,created_at) VALUES (?,?,?,?,'open',?)`,
		record.ID, record.InstanceID, record.Title, nullable(record.OwnerUserID), stamp(record.CreatedAt))
	return err
}

func (s *SQLiteStore) EndRoom(ctx context.Context, id, state, reason string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE room_records SET state=?,reason=?,closed_at=?
        WHERE id=? AND state='open' AND class_id IS NULL`, state, reason, stamp(at), id)
	return err
}

// Rooms attached to an older classroom stay outside the accessible history.
const recordSelect = `SELECT id,instance_id,title,coalesce(owner_user_id,''),state,reason,created_at,closed_at
    FROM room_records WHERE class_id IS NULL`

func scanRecord(row interface{ Scan(...any) error }) (Record, error) {
	var value Record
	var created string
	var closed sql.NullString
	err := row.Scan(&value.ID, &value.InstanceID, &value.Title, &value.OwnerUserID, &value.State, &value.Reason, &created, &closed)
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, ErrNotFound
	}
	if err != nil {
		return Record{}, err
	}
	value.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return Record{}, err
	}
	if closed.Valid {
		at, err := time.Parse(time.RFC3339Nano, closed.String)
		if err != nil {
			return Record{}, err
		}
		value.ClosedAt = &at
	}
	return value, nil
}

func (s *SQLiteStore) GetRoom(ctx context.Context, id string) (Record, error) {
	return scanRecord(s.db.QueryRowContext(ctx, recordSelect+" AND id=?", id))
}

func (s *SQLiteStore) ListOwned(ctx context.Context, ownerID string, limit, offset int) ([]Record, error) {
	rows, err := s.db.QueryContext(ctx, recordSelect+" AND owner_user_id=? ORDER BY created_at DESC,id LIMIT ? OFFSET ?", ownerID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Record, 0)
	for rows.Next() {
		item, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Recover is called once during startup, before accepting traffic. Saving text
// alone cannot resume old Yjs replicas. Runtime rooms end on restart, and an
// unfinished execution is explicitly interrupted, never replayed or rerun.
func (s *SQLiteStore) Recover(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	at := stamp(time.Now())
	if _, err := tx.ExecContext(ctx, `UPDATE room_records SET state='interrupted',reason='server_restarted',closed_at=?
        WHERE state='open' AND class_id IS NULL`, at); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE room_executions SET state='interrupted',cancellation_reason='server_restarted',finished_at=?
        WHERE state='running' AND `+standaloneRoomExecution, at); err != nil {
		return err
	}
	return tx.Commit()
}
