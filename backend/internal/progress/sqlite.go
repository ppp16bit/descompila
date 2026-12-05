package progress

import (
	"context"
	"database/sql"

	"github.com/ppp16bit/descompila/backend/internal/database"
)

type SQLiteStore struct{ db *sql.DB }

func NewSQLite(db *database.SQLite) *SQLiteStore { return &SQLiteStore{db: db.SQL()} }

// Personal counts challenges solved using the results stored for each attempt's
// snapshot. Several successful attempts count as one solved challenge.
func (s *SQLiteStore) Personal(ctx context.Context, userID string) (Summary, error) {
	var summary Summary
	err := s.db.QueryRowContext(ctx, `
        WITH solved AS (
            SELECT DISTINCT challenge_id
            FROM attempts
            WHERE author_user_id = ? AND state = 'completed'
              AND total_count > 0 AND passed_count = total_count
        )
        SELECT COUNT(*), COUNT(s.challenge_id),
               COUNT(*) FILTER (WHERE c.difficulty = 'easy'),
               COUNT(s.challenge_id) FILTER (WHERE c.difficulty = 'easy'),
               COUNT(*) FILTER (WHERE c.difficulty = 'medium'),
               COUNT(s.challenge_id) FILTER (WHERE c.difficulty = 'medium'),
               COUNT(*) FILTER (WHERE c.difficulty = 'hard'),
               COUNT(s.challenge_id) FILTER (WHERE c.difficulty = 'hard')
        FROM challenges c LEFT JOIN solved s ON s.challenge_id = c.id
        WHERE c.catalog_visible = 1`, userID).Scan(
		&summary.ChallengeCount, &summary.SolvedChallengeCount,
		&summary.ByDifficulty.Easy.Total, &summary.ByDifficulty.Easy.Solved,
		&summary.ByDifficulty.Medium.Total, &summary.ByDifficulty.Medium.Solved,
		&summary.ByDifficulty.Hard.Total, &summary.ByDifficulty.Hard.Solved,
	)
	return summary, err
}
