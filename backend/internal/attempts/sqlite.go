package attempts

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
	"github.com/ppp16bit/tcc-project/backend/internal/database"
)

type SQLiteStore struct {
	db  *sql.DB
	now func() time.Time
}

func NewSQLite(db *database.SQLite) *SQLiteStore {
	return &SQLiteStore{db: db.SQL(), now: time.Now}
}

func (s *SQLiteStore) Create(ctx context.Context, challengeID string, source string, authors ...Author) (Attempt, error) {
	var author *Author
	var authorID, authorName any
	if len(authors) > 1 {
		return Attempt{}, errors.New("informe no máximo um autor")
	}
	if len(authors) == 1 {
		value := authors[0]
		if value.UserID == "" || value.Name == "" {
			return Attempt{}, errors.New("autor incompleto")
		}
		author, authorID, authorName = &value, value.UserID, value.Name
	}
	id, err := newID()
	if err != nil {
		return Attempt{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Attempt{}, fmt.Errorf("iniciar tentativa: %w", err)
	}
	defer tx.Rollback()
	snapshot, err := challenges.ReadSnapshot(ctx, tx, challengeID)
	if err != nil {
		return Attempt{}, err
	}
	if snapshot.Status == challenges.StatusArchived {
		return Attempt{}, ErrChallengeArchived
	}
	snapshotJSON, err := json.Marshal(snapshot)
	if err != nil {
		return Attempt{}, fmt.Errorf("codificar snapshot do desafio: %w", err)
	}
	now := s.now().UTC()
	if _, err := tx.ExecContext(ctx, `INSERT INTO attempts
        (id, challenge_id, source, snapshot_json, state, results_json, passed_count,
         total_count, interruption_reason, created_at, completed_at, author_user_id, author_name)
        VALUES (?, ?, ?, ?, ?, '[]', 0, ?, '', ?, NULL, ?, ?)`, id, snapshot.ID, source,
		string(snapshotJSON), StateRunning, len(snapshot.TestCases), formatTime(now), authorID, authorName); err != nil {
		return Attempt{}, fmt.Errorf("criar tentativa: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Attempt{}, fmt.Errorf("confirmar criação da tentativa: %w", err)
	}
	return Attempt{ID: id, Author: author, ChallengeID: snapshot.ID, Source: source, Snapshot: snapshot,
		State: StateRunning, Results: []CaseResult{}, TotalCount: len(snapshot.TestCases), CreatedAt: now}, nil
}

func (s *SQLiteStore) Complete(ctx context.Context, id string, completion Completion) (Attempt, error) {
	resultsJSON, err := json.Marshal(completion.Results)
	if err != nil {
		return Attempt{}, fmt.Errorf("codificar resultados da tentativa: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Attempt{}, fmt.Errorf("iniciar conclusão da tentativa: %w", err)
	}
	defer tx.Rollback()
	now := s.now().UTC()
	result, err := tx.ExecContext(ctx, `UPDATE attempts SET state = ?, results_json = ?, passed_count = ?,
        interruption_reason = ?, completed_at = ? WHERE id = ? AND state = ? AND `+catalogAttempt, completion.State,
		string(resultsJSON), completion.PassedCount, completion.InterruptionReason, formatTime(now), id, StateRunning)
	if err != nil {
		return Attempt{}, fmt.Errorf("concluir tentativa: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return Attempt{}, fmt.Errorf("confirmar conclusão da tentativa: %w", err)
	}
	if changed == 0 {
		var exists int
		if err := tx.QueryRowContext(ctx, "SELECT 1 FROM attempts WHERE id = ? AND "+catalogAttempt, id).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return Attempt{}, ErrNotFound
		} else if err != nil {
			return Attempt{}, fmt.Errorf("consultar tentativa: %w", err)
		}
		return Attempt{}, errors.New("a tentativa já foi finalizada")
	}
	attempt, err := scanAttempt(tx.QueryRowContext(ctx, attemptSelect+" WHERE id = ? AND "+catalogAttempt, id))
	if err != nil {
		return Attempt{}, err
	}
	if err := tx.Commit(); err != nil {
		return Attempt{}, fmt.Errorf("confirmar conclusão da tentativa: %w", err)
	}
	return attempt, nil
}

func (s *SQLiteStore) SaveProgress(ctx context.Context, id string, results []CaseResult, passed int) error {
	encoded, err := json.Marshal(results)
	if err != nil {
		return fmt.Errorf("codificar progresso da tentativa: %w", err)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE attempts SET results_json = ?, passed_count = ?
        WHERE id = ? AND state = ? AND `+catalogAttempt, string(encoded), passed, id, StateRunning)
	if err != nil {
		return fmt.Errorf("salvar progresso da tentativa: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("confirmar progresso da tentativa: %w", err)
	}
	if changed == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) Get(ctx context.Context, id string) (Attempt, error) {
	return s.get(ctx, "id = ?", id)
}

func (s *SQLiteStore) GetForAuthor(ctx context.Context, id, authorID string) (Attempt, error) {
	if authorID == "" {
		return Attempt{}, ErrNotFound
	}
	return s.get(ctx, "id = ? AND author_user_id = ?", id, authorID)
}

func (s *SQLiteStore) get(ctx context.Context, predicate string, parameters ...any) (Attempt, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Attempt{}, fmt.Errorf("iniciar leitura da tentativa: %w", err)
	}
	defer tx.Rollback()
	attempt, err := scanAttempt(tx.QueryRowContext(ctx, attemptSelect+" WHERE "+predicate+" AND "+catalogAttempt, parameters...))
	if err != nil {
		return Attempt{}, err
	}
	review, err := getReviewFrom(tx.QueryRowContext(ctx, reviewSelect+" WHERE attempt_id = ?", attempt.ID))
	if err == nil {
		attempt.Review = &review
	} else if !errors.Is(err, ErrReviewNotFound) {
		return Attempt{}, err
	}
	if err := tx.Commit(); err != nil {
		return Attempt{}, fmt.Errorf("confirmar leitura da tentativa: %w", err)
	}
	return attempt, nil
}

func (s *SQLiteStore) List(ctx context.Context, challengeID string, limit, offset int) ([]Summary, error) {
	return s.list(ctx, "challenge_id = ?", []any{challengeID}, limit, offset)
}

func (s *SQLiteStore) ListForAuthor(ctx context.Context, challengeID, authorID string, limit, offset int) ([]Summary, error) {
	if authorID == "" {
		return []Summary{}, nil
	}
	return s.list(ctx, "challenge_id = ? AND author_user_id = ?", []any{challengeID, authorID}, limit, offset)
}

func (s *SQLiteStore) list(ctx context.Context, predicate string, parameters []any, limit, offset int) ([]Summary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, challenge_id, state, passed_count, total_count,
        interruption_reason, created_at, completed_at, author_user_id, author_name FROM attempts
        WHERE `+predicate+" AND "+catalogAttempt+` ORDER BY created_at DESC, id ASC LIMIT ? OFFSET ?`,
		append(parameters, limit, offset)...)
	if err != nil {
		return nil, fmt.Errorf("listar tentativas: %w", err)
	}
	defer rows.Close()
	items := make([]Summary, 0)
	for rows.Next() {
		var item Summary
		var created string
		var completed sql.NullString
		var authorID, authorName sql.NullString
		if err := rows.Scan(&item.ID, &item.ChallengeID, &item.State, &item.PassedCount, &item.TotalCount,
			&item.InterruptionReason, &created, &completed, &authorID, &authorName); err != nil {
			return nil, fmt.Errorf("ler tentativa da lista: %w", err)
		}
		item.CreatedAt, err = parseTime(created)
		if err != nil {
			return nil, err
		}
		item.CompletedAt, err = parseOptionalTime(completed)
		if err != nil {
			return nil, err
		}
		if authorID.Valid {
			item.Author = &Author{UserID: authorID.String, Name: authorName.String}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("percorrer tentativas: %w", err)
	}
	return items, nil
}

func (s *SQLiteStore) InterruptRunning(ctx context.Context, reason string) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin attempt recovery: %w", err)
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT id, results_json, total_count FROM attempts WHERE state = ? AND "+catalogAttempt, StateRunning)
	if err != nil {
		return 0, fmt.Errorf("list pending attempts: %w", err)
	}
	type pending struct {
		id      string
		results []CaseResult
		total   int
	}
	pendings := make([]pending, 0)
	for rows.Next() {
		var item pending
		var encoded string
		if err := rows.Scan(&item.id, &encoded, &item.total); err != nil {
			rows.Close()
			return 0, fmt.Errorf("read pending attempt: %w", err)
		}
		if err := json.Unmarshal([]byte(encoded), &item.results); err != nil {
			rows.Close()
			return 0, fmt.Errorf("decode pending attempt: %w", err)
		}
		pendings = append(pendings, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("iterate pending attempts: %w", err)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("close pending attempts query: %w", err)
	}
	now := s.now().UTC()
	for _, item := range pendings {
		appendNotRun(&item.results, len(item.results), item.total, reason)
		encoded, err := json.Marshal(item.results)
		if err != nil {
			return 0, fmt.Errorf("encode recovered attempt results: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE attempts SET state = ?, results_json = ?,
            interruption_reason = ?, completed_at = ? WHERE id = ? AND state = ?`, StateInterrupted,
			string(encoded), reason, formatTime(now), item.id, StateRunning); err != nil {
			return 0, fmt.Errorf("mark pending attempt as interrupted: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit attempt recovery: %w", err)
	}
	return len(pendings), nil
}

// Private challenges from older databases remain outside the catalog.
const catalogAttempt = `EXISTS (SELECT 1 FROM challenges c WHERE c.id = attempts.challenge_id AND c.class_id IS NULL)`

const attemptSelect = `SELECT id, challenge_id, source, snapshot_json, state, results_json,
    passed_count, total_count, interruption_reason, created_at, completed_at, author_user_id, author_name FROM attempts`

type rowScanner interface{ Scan(...any) error }

func scanAttempt(row rowScanner) (Attempt, error) {
	var attempt Attempt
	var snapshotJSON, resultsJSON, created string
	var completed sql.NullString
	var authorID, authorName sql.NullString
	if err := row.Scan(&attempt.ID, &attempt.ChallengeID, &attempt.Source, &snapshotJSON, &attempt.State,
		&resultsJSON, &attempt.PassedCount, &attempt.TotalCount, &attempt.InterruptionReason, &created, &completed, &authorID, &authorName); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Attempt{}, ErrNotFound
		}
		return Attempt{}, fmt.Errorf("ler tentativa: %w", err)
	}
	if authorID.Valid {
		attempt.Author = &Author{UserID: authorID.String, Name: authorName.String}
	}
	if err := json.Unmarshal([]byte(snapshotJSON), &attempt.Snapshot); err != nil {
		return Attempt{}, fmt.Errorf("decodificar snapshot da tentativa: %w", err)
	}
	if err := json.Unmarshal([]byte(resultsJSON), &attempt.Results); err != nil {
		return Attempt{}, fmt.Errorf("decodificar resultados da tentativa: %w", err)
	}
	var err error
	attempt.CreatedAt, err = parseTime(created)
	if err != nil {
		return Attempt{}, err
	}
	attempt.CompletedAt, err = parseOptionalTime(completed)
	if err != nil {
		return Attempt{}, err
	}
	return attempt, nil
}

func newID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("gerar identificador da tentativa: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}

func formatTime(value time.Time) string { return value.UTC().Format("2006-01-02T15:04:05.000000000Z") }

func parseTime(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("ler data armazenada da tentativa: %w", err)
	}
	return parsed.UTC(), nil
}

func parseOptionalTime(value sql.NullString) (*time.Time, error) {
	if !value.Valid {
		return nil, nil
	}
	parsed, err := parseTime(value.String)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
