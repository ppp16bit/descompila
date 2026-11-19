package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/database"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type SQLiteStore struct{ db *sql.DB }

func NewSQLite(db *database.SQLite) *SQLiteStore { return &SQLiteStore{db: db.SQL()} }

func (s *SQLiteStore) CreateUser(ctx context.Context, values NewUser) error {
	u := values.User
	_, err := s.db.ExecContext(ctx, `INSERT INTO users
		(id, name, name_key, password_hash, profile_role, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		u.ID, u.Name, values.NameKey, values.PasswordHash, u.Role, u.CreatedAt.Format(time.RFC3339Nano))
	var sqliteError *sqlite.Error
	if errors.As(err, &sqliteError) && sqliteError.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return ErrNameTaken
	}
	if err != nil {
		return fmt.Errorf("criar usuário: %w", err)
	}
	return nil
}

func (s *SQLiteStore) FindCredentials(ctx context.Context, nameKey string) (Credentials, error) {
	var values Credentials
	var created string
	err := s.db.QueryRowContext(ctx, `SELECT id, name, profile_role, created_at, password_hash
		FROM users WHERE name_key = ?`, nameKey).Scan(
		&values.User.ID, &values.User.Name, &values.User.Role, &created, &values.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return Credentials{}, ErrCredentials
	}
	if err != nil {
		return Credentials{}, fmt.Errorf("consultar credencial: %w", err)
	}
	values.User.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	return values, err
}

func (s *SQLiteStore) CreateSession(ctx context.Context, values NewSession) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("iniciar sessão: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_sessions WHERE expires_at <= ?`, values.CreatedAt.Unix()); err != nil {
		return fmt.Errorf("remover sessões expiradas: %w", err)
	}
	if values.PreviousHash != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM user_sessions WHERE token_hash = ?`, values.PreviousHash); err != nil {
			return fmt.Errorf("substituir sessão anterior: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_sessions WHERE token_hash IN (
		SELECT token_hash FROM user_sessions WHERE user_id = ?
		ORDER BY created_at DESC, token_hash DESC LIMIT -1 OFFSET ?
	)`, values.UserID, MaxSessionsPerUser-1); err != nil {
		return fmt.Errorf("limitar sessões do usuário: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO user_sessions
		(token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		values.TokenHash, values.UserID, values.CreatedAt.Unix(), values.ExpiresAt.Unix()); err != nil {
		return fmt.Errorf("criar sessão: %w", err)
	}
	return tx.Commit()
}

func (s *SQLiteStore) FindSession(ctx context.Context, hash string, now time.Time) (Session, error) {
	var session Session
	var created string
	var expires int64
	err := s.db.QueryRowContext(ctx, `SELECT u.id, u.name, u.profile_role, u.created_at, s.expires_at
		FROM user_sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, hash, now.Unix()).Scan(
		&session.User.ID, &session.User.Name, &session.User.Role, &created, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("consultar sessão: %w", err)
	}
	session.User.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	session.ExpiresAt = time.Unix(expires, 0).UTC()
	return session, err
}

func (s *SQLiteStore) RevokeSession(ctx context.Context, hash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM user_sessions WHERE token_hash = ?`, hash)
	if err != nil {
		return fmt.Errorf("revogar sessão: %w", err)
	}
	return nil
}
