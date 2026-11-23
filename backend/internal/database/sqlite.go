package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

type SQLite struct {
	db *sql.DB
}

func OpenSQLite(ctx context.Context, path string) (*SQLite, error) {
	if path == "" {
		return nil, errors.New("database path is empty")
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, fmt.Errorf("open private database file: %w", err)
		}
		permissionErr := file.Chmod(0o600)
		closeErr := file.Close()
		if err := errors.Join(permissionErr, closeErr); err != nil {
			return nil, fmt.Errorf("secure database file: %w", err)
		}
		for _, suffix := range []string{"-wal", "-shm", "-journal"} {
			companion := path + suffix
			info, err := os.Lstat(companion)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("inspect SQLite auxiliary file: %w", err)
			}
			if !info.Mode().IsRegular() {
				return nil, errors.New("SQLite auxiliary path is not a regular file")
			}
			if err := os.Chmod(companion, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("secure SQLite auxiliary file: %w", err)
			}
		}
	}
	dsn := path
	if !strings.HasPrefix(path, "file:") && path != ":memory:" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		dsn = (&url.URL{Scheme: "file", Path: absolute}).String()
	}
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	params := url.Values{"_pragma": {"busy_timeout(5000)", "foreign_keys(ON)"}}
	db, err := sql.Open("sqlite", dsn+separator+params.Encode())
	if err != nil {
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout = 5000"); err != nil {
		db.Close()
		return nil, fmt.Errorf("configure SQLite busy timeout: %w", err)
	}
	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable SQLite foreign keys: %w", err)
	}
	if path != ":memory:" {
		if _, err := db.ExecContext(ctx, "PRAGMA journal_mode = WAL"); err != nil {
			db.Close()
			return nil, fmt.Errorf("enable SQLite WAL: %w", err)
		}
	}
	if err := applyMigrations(ctx, db, migrationFiles); err != nil {
		db.Close()
		return nil, err
	}
	return &SQLite{db: db}, nil
}

func (s *SQLite) SQL() *sql.DB { return s.db }

func (s *SQLite) Close() error { return s.db.Close() }
