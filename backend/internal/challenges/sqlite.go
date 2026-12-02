package challenges

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/database"
)

type SQLiteStore struct {
	db  *sql.DB
	now func() time.Time
}

func NewSQLite(db *database.SQLite) *SQLiteStore {
	return &SQLiteStore{db: db.SQL(), now: time.Now}
}

func (s *SQLiteStore) Create(ctx context.Context, values Values) (Challenge, error) {
	id, err := newID()
	if err != nil {
		return Challenge{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Challenge{}, fmt.Errorf("iniciar criação do desafio: %w", err)
	}
	defer tx.Rollback()
	if err := insertChallenge(ctx, tx, id, values, StatusActive, "", s.now()); err != nil {
		return Challenge{}, err
	}
	challenge, err := ReadSnapshot(ctx, tx, id)
	if err != nil {
		return Challenge{}, err
	}
	if err := tx.Commit(); err != nil {
		return Challenge{}, fmt.Errorf("confirmar criação do desafio: %w", err)
	}
	return challenge, nil
}

func insertChallenge(ctx context.Context, tx *sql.Tx, id string, values Values, status Status, catalogKey string, now time.Time) error {
	timestamp := formatTime(now)
	difficulty := values.Difficulty
	if difficulty == "" {
		difficulty = DifficultyEasy
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO challenges
        (id, title, difficulty, description, initial_source, status, created_at, updated_at, catalog_key)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, COALESCE(NULLIF(?, ''), (SELECT key FROM challenge_catalog_templates WHERE seed_title = ?)))`,
		id, values.Title, difficulty, values.Description, values.InitialSource, status, timestamp, timestamp, catalogKey, values.Title); err != nil {
		return fmt.Errorf("insert challenge: %w", err)
	}
	return insertTestCases(ctx, tx, id, values.TestCases)
}

func (s *SQLiteStore) Get(ctx context.Context, id string) (Challenge, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Challenge{}, fmt.Errorf("iniciar leitura do desafio: %w", err)
	}
	defer tx.Rollback()
	challenge, err := ReadSnapshot(ctx, tx, id)
	if err != nil {
		return Challenge{}, err
	}
	if err := tx.Commit(); err != nil {
		return Challenge{}, fmt.Errorf("confirmar leitura do desafio: %w", err)
	}
	return challenge, nil
}

// Existing private records stay outside the catalog after their feature is retired.
func (s *SQLiteStore) List(ctx context.Context, status Status, limit, offset int) (Page, error) {
	where := " WHERE c.class_id IS NULL"
	args := make([]any, 0, 3)
	if status != "" {
		where += " AND c.status = ?"
		args = append(args, status)
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Page{}, fmt.Errorf("iniciar leitura do catálogo: %w", err)
	}
	defer tx.Rollback()
	var page Page
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM challenges c"+where, args...).Scan(&page.Total); err != nil {
		return Page{}, fmt.Errorf("contar desafios do catálogo: %w", err)
	}
	query := `SELECT c.id, c.title, c.difficulty, c.status, COUNT(tc.position), c.created_at, c.updated_at
        FROM challenges c LEFT JOIN challenge_test_cases tc ON tc.challenge_id = c.id AND tc.hidden = 0
        LEFT JOIN challenge_catalog_templates template ON template.key = c.catalog_key` + where +
		` GROUP BY c.id, c.title, c.difficulty, c.status, c.created_at, c.updated_at, template.position
        ORDER BY CASE c.difficulty WHEN 'easy' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END,
                 template.position IS NULL, template.position ASC, c.updated_at DESC, c.id ASC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return Page{}, fmt.Errorf("listar desafios: %w", err)
	}
	defer rows.Close()
	page.Items = make([]Summary, 0)
	for rows.Next() {
		var item Summary
		var created, updated string
		if err := rows.Scan(&item.ID, &item.Title, &item.Difficulty, &item.Status, &item.TestCaseCount, &created, &updated); err != nil {
			return Page{}, fmt.Errorf("ler desafio da lista: %w", err)
		}
		item.CreatedAt, err = parseTime(created)
		if err != nil {
			return Page{}, err
		}
		item.UpdatedAt, err = parseTime(updated)
		if err != nil {
			return Page{}, err
		}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("percorrer desafios: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Page{}, fmt.Errorf("confirmar leitura do catálogo: %w", err)
	}
	return page, nil
}

func (s *SQLiteStore) Update(ctx context.Context, id string, values Values) (Challenge, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Challenge{}, fmt.Errorf("iniciar atualização do desafio: %w", err)
	}
	defer tx.Rollback()
	now := s.now().UTC()
	result, err := tx.ExecContext(ctx, `UPDATE challenges
        SET title = ?, description = ?, initial_source = ?, difficulty = COALESCE(NULLIF(?, ''), difficulty), updated_at = ? WHERE id = ? AND class_id IS NULL`,
		values.Title, values.Description, values.InitialSource, values.Difficulty, formatTime(now), id)
	if err != nil {
		return Challenge{}, fmt.Errorf("atualizar desafio: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return Challenge{}, fmt.Errorf("confirmar atualização do desafio: %w", err)
	}
	if changed == 0 {
		return Challenge{}, ErrNotFound
	}
	if err := replaceTestCases(ctx, tx, id, values.TestCases); err != nil {
		return Challenge{}, err
	}
	challenge, err := ReadSnapshot(ctx, tx, id)
	if err != nil {
		return Challenge{}, err
	}
	if err := tx.Commit(); err != nil {
		return Challenge{}, fmt.Errorf("confirmar atualização do desafio: %w", err)
	}
	return challenge, nil
}

func (s *SQLiteStore) SetStatus(ctx context.Context, id string, status Status) (Challenge, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Challenge{}, fmt.Errorf("iniciar alteração de status: %w", err)
	}
	defer tx.Rollback()
	var current Status
	if err := tx.QueryRowContext(ctx, "SELECT status FROM challenges WHERE id = ? AND class_id IS NULL", id).Scan(&current); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Challenge{}, ErrNotFound
		}
		return Challenge{}, fmt.Errorf("ler status do desafio: %w", err)
	}
	if current != status {
		now := s.now().UTC()
		if _, err := tx.ExecContext(ctx, "UPDATE challenges SET status = ?, updated_at = ? WHERE id = ?", status, formatTime(now), id); err != nil {
			return Challenge{}, fmt.Errorf("alterar status do desafio: %w", err)
		}
	}
	challenge, err := ReadSnapshot(ctx, tx, id)
	if err != nil {
		return Challenge{}, err
	}
	if err := tx.Commit(); err != nil {
		return Challenge{}, fmt.Errorf("confirmar alteração de status: %w", err)
	}
	return challenge, nil
}

// ReadSnapshot uses the caller's transaction so admission and the test cases
// can be read together with any write that depends on this version.
func ReadSnapshot(ctx context.Context, tx *sql.Tx, id string) (Challenge, error) {
	var challenge Challenge
	var created, updated, catalogKey string
	err := tx.QueryRowContext(ctx, `SELECT id, title, difficulty, description, initial_source, status, created_at, updated_at, COALESCE(catalog_key, '')
        FROM challenges WHERE id = ? AND class_id IS NULL`, id).Scan(&challenge.ID, &challenge.Title, &challenge.Difficulty,
		&challenge.Description, &challenge.InitialSource, &challenge.Status, &created, &updated, &catalogKey)
	if errors.Is(err, sql.ErrNoRows) {
		return Challenge{}, ErrNotFound
	}
	if err != nil {
		return Challenge{}, fmt.Errorf("ler desafio: %w", err)
	}
	challenge.CreatedAt, err = parseTime(created)
	if err != nil {
		return Challenge{}, err
	}
	challenge.UpdatedAt, err = parseTime(updated)
	if err != nil {
		return Challenge{}, err
	}
	challenge.Visualization = visualizationNumber(catalogKey)
	rows, err := tx.QueryContext(ctx, `SELECT inputs_json, expected_output, hidden FROM challenge_test_cases
        WHERE challenge_id = ? ORDER BY position ASC`, id)
	if err != nil {
		return Challenge{}, fmt.Errorf("listar casos do desafio: %w", err)
	}
	defer rows.Close()
	challenge.TestCases = make([]TestCase, 0)
	challenge.Examples = make([]ExampleExplanation, 0)
	for rows.Next() {
		var item TestCase
		var inputs string
		if err := rows.Scan(&inputs, &item.ExpectedOutput, &item.Hidden); err != nil {
			return Challenge{}, fmt.Errorf("ler caso do desafio: %w", err)
		}
		if err := json.Unmarshal([]byte(inputs), &item.Inputs); err != nil {
			return Challenge{}, fmt.Errorf("decodificar entradas do caso: %w", err)
		}
		challenge.TestCases = append(challenge.TestCases, item)
		if !item.Hidden {
			challenge.Examples = append(challenge.Examples, explainExample(catalogKey, item))
		}
	}
	if err := rows.Err(); err != nil {
		return Challenge{}, fmt.Errorf("percorrer casos do desafio: %w", err)
	}
	return challenge, nil
}

func replaceTestCases(ctx context.Context, tx *sql.Tx, id string, cases []TestCase) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM challenge_test_cases WHERE challenge_id = ?", id); err != nil {
		return fmt.Errorf("replace challenge test cases: %w", err)
	}
	return insertTestCases(ctx, tx, id, cases)
}

func insertTestCases(ctx context.Context, tx *sql.Tx, id string, cases []TestCase) error {
	for position, item := range cases {
		inputs, err := json.Marshal(cloneInputs(item.Inputs))
		if err != nil {
			return fmt.Errorf("encode test case inputs: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO challenge_test_cases
            (challenge_id, position, inputs_json, expected_output, hidden) VALUES (?, ?, ?, ?, ?)`,
			id, position, string(inputs), item.ExpectedOutput, item.Hidden); err != nil {
			return fmt.Errorf("insert challenge test case: %w", err)
		}
	}
	return nil
}

func newID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate challenge ID: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}

func cloneInputs(inputs []string) []string {
	cloned := make([]string, len(inputs))
	copy(cloned, inputs)
	return cloned
}

func formatTime(value time.Time) string { return value.UTC().Format("2006-01-02T15:04:05.000000000Z") }

func parseTime(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("ler data armazenada do desafio: %w", err)
	}
	return parsed.UTC(), nil
}
