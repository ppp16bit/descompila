package progress

import (
	"context"
	"database/sql"

	"github.com/ppp16bit/descompila/backend/internal/database"
)

type SQLiteStore struct{ db *sql.DB }

func NewSQLite(db *database.SQLite) *SQLiteStore { return &SQLiteStore{db: db.SQL()} }

// Use the evaluator's persisted totals for the attempt snapshot, even when the
// challenge has since changed. A partial or empty evaluation cannot solve it.
const attemptCounts = `
    COUNT(*) AS attempts,
    COUNT(*) FILTER (WHERE a.state = 'completed') AS completed,
    COUNT(*) FILTER (WHERE a.state = 'completed' AND a.total_count > 0 AND a.passed_count = a.total_count) AS passed,
    COUNT(*) FILTER (WHERE a.state <> 'running' AND r.verdict = 'approved') AS approved,
    COUNT(*) FILTER (WHERE a.state <> 'running' AND r.verdict = 'needs_revision') AS needs_revision`

const summedCounts = `
    COALESCE(SUM(attempts), 0), COALESCE(SUM(completed), 0), COALESCE(SUM(passed), 0),
    COALESCE(SUM(approved), 0), COALESCE(SUM(needs_revision), 0)`

const visibleChallenges = `
    WITH visible AS (
        SELECT c.id, c.title, c.status, c.difficulty, c.updated_at
        FROM challenges c
        WHERE c.class_id IS NULL
    )`

const personalCounts = `
    , totals AS (
        SELECT a.challenge_id, ` + attemptCounts + `
        FROM attempts a JOIN scoped c ON c.id = a.challenge_id
        LEFT JOIN attempt_reviews r ON r.attempt_id = a.id
        WHERE a.author_user_id = @user_id
        GROUP BY a.challenge_id
    )`

func (s *SQLiteStore) Personal(ctx context.Context, userID string, limit, offset int) (PersonalPage, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return PersonalPage{}, err
	}
	defer tx.Rollback()

	page := PersonalPage{Items: []Challenge{}, Limit: limit, Offset: offset}
	author := sql.Named("user_id", userID)
	counts := &page.Summary.Counts
	if err := tx.QueryRowContext(ctx, visibleChallenges+`, scoped AS (SELECT id FROM visible)`+personalCounts+`
        SELECT COUNT(c.id), COUNT(*) FILTER (WHERE t.passed > 0), `+summedCounts+`,
               COUNT(*) FILTER (WHERE c.difficulty = 'easy'), COUNT(*) FILTER (WHERE c.difficulty = 'easy' AND t.passed > 0),
               COUNT(*) FILTER (WHERE c.difficulty = 'medium'), COUNT(*) FILTER (WHERE c.difficulty = 'medium' AND t.passed > 0),
               COUNT(*) FILTER (WHERE c.difficulty = 'hard'), COUNT(*) FILTER (WHERE c.difficulty = 'hard' AND t.passed > 0)
        FROM visible c LEFT JOIN totals t ON t.challenge_id = c.id`, author).Scan(
		&page.Summary.ChallengeCount, &page.Summary.SolvedChallengeCount, &counts.AttemptCount,
		&counts.CompletedAttemptCount, &counts.PassedAttemptCount, &counts.ApprovedReviewCount, &counts.NeedsRevisionReviewCount,
		&page.Summary.ByDifficulty.Easy.Total, &page.Summary.ByDifficulty.Easy.Solved,
		&page.Summary.ByDifficulty.Medium.Total, &page.Summary.ByDifficulty.Medium.Solved,
		&page.Summary.ByDifficulty.Hard.Total, &page.Summary.ByDifficulty.Hard.Solved,
	); err != nil {
		return PersonalPage{}, err
	}

	rows, err := tx.QueryContext(ctx, visibleChallenges+`
        , scoped AS (
            SELECT * FROM visible ORDER BY updated_at DESC, id ASC LIMIT @limit OFFSET @offset
        )`+personalCounts+`
        SELECT c.id, c.title, c.status, c.difficulty, COALESCE(t.passed > 0, 0),
               COALESCE(t.attempts, 0), COALESCE(t.completed, 0), COALESCE(t.passed, 0),
               COALESCE(t.approved, 0), COALESCE(t.needs_revision, 0)
        FROM scoped c LEFT JOIN totals t ON t.challenge_id = c.id
        ORDER BY c.updated_at DESC, c.id ASC`, author, sql.Named("limit", limit), sql.Named("offset", offset))
	if err != nil {
		return PersonalPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var item Challenge
		counts := &item.Counts
		if err := rows.Scan(&item.ID, &item.Title, &item.Status, &item.Difficulty, &item.Solved,
			&counts.AttemptCount, &counts.CompletedAttemptCount, &counts.PassedAttemptCount, &counts.ApprovedReviewCount, &counts.NeedsRevisionReviewCount); err != nil {
			return PersonalPage{}, err
		}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return PersonalPage{}, err
	}
	if err := tx.Commit(); err != nil {
		return PersonalPage{}, err
	}
	return page, nil
}
