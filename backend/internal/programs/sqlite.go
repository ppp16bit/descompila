package programs

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/database"
)

type SQLiteStore struct {
	db    *sql.DB
	now   func() time.Time
	owner *database.SQLite
}

func OpenSQLite(ctx context.Context, path string) (*SQLiteStore, error) {
	db, err := database.OpenSQLite(ctx, path)
	if err != nil {
		return nil, err
	}
	return &SQLiteStore{db: db.SQL(), now: time.Now, owner: db}, nil
}

func NewSQLite(db *database.SQLite) *SQLiteStore {
	return &SQLiteStore{db: db.SQL(), now: time.Now}
}

func (s *SQLiteStore) Close() error {
	if s.owner != nil {
		return s.owner.Close()
	}
	return nil
}

func (s *SQLiteStore) Create(ctx context.Context, values Values) (Program, error) {
	id, err := newID()
	if err != nil {
		return Program{}, err
	}
	now := s.now().UTC()
	acceptedInputs := cloneInputs(values.Inputs)
	inputs, err := json.Marshal(acceptedInputs)
	if err != nil {
		return Program{}, fmt.Errorf("codificar entradas: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO programs
        (id, name, source, inputs_json, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, values.Name, values.Source, string(inputs), formatTime(now), formatTime(now))
	if err != nil {
		return Program{}, fmt.Errorf("criar programa: %w", err)
	}
	return Program{ID: id, Name: values.Name, Source: values.Source, Inputs: acceptedInputs, CreatedAt: now, UpdatedAt: now}, nil
}

func (s *SQLiteStore) Get(ctx context.Context, id string) (Program, error) {
	return scanProgram(s.db.QueryRowContext(ctx, `SELECT id, name, source, inputs_json, created_at, updated_at
        FROM programs WHERE id = ?`, id))
}

func (s *SQLiteStore) List(ctx context.Context, limit, offset int) ([]Summary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, created_at, updated_at FROM programs
        ORDER BY updated_at DESC, id ASC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("listar programas: %w", err)
	}
	defer rows.Close()
	items := make([]Summary, 0)
	for rows.Next() {
		var item Summary
		var created, updated string
		if err := rows.Scan(&item.ID, &item.Name, &created, &updated); err != nil {
			return nil, fmt.Errorf("ler programa da lista: %w", err)
		}
		item.CreatedAt, err = parseTime(created)
		if err != nil {
			return nil, err
		}
		item.UpdatedAt, err = parseTime(updated)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("percorrer programas: %w", err)
	}
	return items, nil
}

func (s *SQLiteStore) Update(ctx context.Context, id string, values Values) (Program, error) {
	inputs, err := json.Marshal(cloneInputs(values.Inputs))
	if err != nil {
		return Program{}, fmt.Errorf("codificar entradas: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Program{}, fmt.Errorf("iniciar atualização: %w", err)
	}
	defer tx.Rollback()
	now := s.now().UTC()
	result, err := tx.ExecContext(ctx, `UPDATE programs SET name = ?, source = ?, inputs_json = ?, updated_at = ? WHERE id = ?`,
		values.Name, values.Source, string(inputs), formatTime(now), id)
	if err != nil {
		return Program{}, fmt.Errorf("atualizar programa: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return Program{}, fmt.Errorf("confirmar atualização: %w", err)
	}
	if changed == 0 {
		return Program{}, ErrNotFound
	}
	program, err := scanProgram(tx.QueryRowContext(ctx, `SELECT id, name, source, inputs_json, created_at, updated_at
        FROM programs WHERE id = ?`, id))
	if err != nil {
		return Program{}, err
	}
	if err := tx.Commit(); err != nil {
		return Program{}, fmt.Errorf("confirmar atualização: %w", err)
	}
	return program, nil
}

func (s *SQLiteStore) Delete(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM programs WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("excluir programa: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("confirmar exclusão: %w", err)
	}
	if changed == 0 {
		return ErrNotFound
	}
	return nil
}

type rowScanner interface{ Scan(...any) error }

func scanProgram(row rowScanner) (Program, error) {
	var program Program
	var inputs, created, updated string
	if err := row.Scan(&program.ID, &program.Name, &program.Source, &inputs, &created, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Program{}, ErrNotFound
		}
		return Program{}, fmt.Errorf("ler programa: %w", err)
	}
	if err := json.Unmarshal([]byte(inputs), &program.Inputs); err != nil {
		return Program{}, fmt.Errorf("decodificar entradas armazenadas: %w", err)
	}
	var err error
	program.CreatedAt, err = parseTime(created)
	if err != nil {
		return Program{}, err
	}
	program.UpdatedAt, err = parseTime(updated)
	if err != nil {
		return Program{}, err
	}
	return program, nil
}

func newID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("gerar identificador: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}

func formatTime(value time.Time) string { return value.UTC().Format("2006-01-02T15:04:05.000000000Z") }
func parseTime(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("ler data armazenada: %w", err)
	}
	return parsed.UTC(), nil
}
func cloneInputs(inputs []string) []string {
	cloned := make([]string, len(inputs))
	copy(cloned, inputs)
	return cloned
}
