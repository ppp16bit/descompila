package layouts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/database"
)

type Saved struct {
	Layout    *Layout    `json:"layout"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

type SQLiteStore struct{ db *sql.DB }

func NewSQLite(db *database.SQLite) *SQLiteStore { return &SQLiteStore{db: db.SQL()} }

func (s *SQLiteStore) Get(ctx context.Context, userID string, workspace Context) (Saved, error) {
	if !workspace.Valid() {
		return Saved{}, ErrContext
	}
	var encoded, updated string
	err := s.db.QueryRowContext(ctx, "SELECT layout_json, updated_at FROM workspace_layouts WHERE user_id = ? AND context = ?",
		userID, workspace).Scan(&encoded, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Saved{}, nil
	}
	if err != nil {
		return Saved{}, err
	}
	value, err := Decode([]byte(encoded))
	if err != nil {
		// Older or invalid saved trees must not prevent opening the workspace.
		// Keep the row intact until an explicit save or reset.
		return Saved{}, nil
	}
	at, err := time.Parse(time.RFC3339Nano, updated)
	if err != nil {
		return Saved{}, nil
	}
	return Saved{Layout: &value, UpdatedAt: &at}, nil
}

func (s *SQLiteStore) Put(ctx context.Context, userID string, workspace Context, value Layout) (Saved, error) {
	if !workspace.Valid() {
		return Saved{}, ErrContext
	}
	if err := value.Validate(); err != nil {
		return Saved{}, err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return Saved{}, err
	}
	now := time.Now().UTC()
	_, err = s.db.ExecContext(ctx, `
        INSERT INTO workspace_layouts (user_id, context, layout_json, updated_at) VALUES (?, ?, ?, ?)
        ON CONFLICT (user_id, context) DO UPDATE SET
            layout_json = excluded.layout_json, updated_at = excluded.updated_at`, userID, workspace, string(encoded), now.Format(time.RFC3339Nano))
	if err != nil {
		return Saved{}, err
	}
	return Saved{Layout: &value, UpdatedAt: &now}, nil
}

func (s *SQLiteStore) Reset(ctx context.Context, userID string, workspace Context) error {
	if !workspace.Valid() {
		return ErrContext
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM workspace_layouts WHERE user_id = ? AND context = ?", userID, workspace)
	return err
}
