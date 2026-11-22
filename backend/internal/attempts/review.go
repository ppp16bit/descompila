package attempts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const reviewSelect = `SELECT attempt_id, reviewer_name, comment, verdict, created_at, updated_at, reviewer_user_id
    FROM attempt_reviews`

func (s *SQLiteStore) PutReview(ctx context.Context, attemptID string, values ReviewValues) (Review, bool, error) {
	return s.putReview(ctx, attemptID, values, "id = ?", attemptID)
}

func (s *SQLiteStore) PutReviewForAuthor(ctx context.Context, attemptID string, values ReviewValues) (Review, bool, error) {
	if values.ReviewerUserID == "" {
		return Review{}, false, ErrNotFound
	}
	return s.putReview(ctx, attemptID, values, "id = ? AND author_user_id = ?", attemptID, values.ReviewerUserID)
}

func (s *SQLiteStore) putReview(ctx context.Context, attemptID string, values ReviewValues, predicate string, parameters ...any) (Review, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Review{}, false, fmt.Errorf("iniciar gravação do parecer: %w", err)
	}
	defer tx.Rollback()

	var state State
	if err := tx.QueryRowContext(ctx, "SELECT state FROM attempts WHERE "+predicate+" AND "+catalogAttempt, parameters...).Scan(&state); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Review{}, false, ErrNotFound
		}
		return Review{}, false, fmt.Errorf("consultar tentativa do parecer: %w", err)
	}
	if state == StateRunning {
		return Review{}, false, ErrAttemptNotFinished
	}

	var previousUserID sql.NullString
	err = tx.QueryRowContext(ctx, "SELECT reviewer_user_id FROM attempt_reviews WHERE attempt_id = ?", attemptID).Scan(&previousUserID)
	created := errors.Is(err, sql.ErrNoRows)
	if err != nil && !created {
		return Review{}, false, fmt.Errorf("consultar parecer atual: %w", err)
	}
	if previousUserID.Valid && previousUserID.String != values.ReviewerUserID {
		return Review{}, false, ErrReviewAuthorConflict
	}
	var reviewerID any
	if values.ReviewerUserID != "" {
		reviewerID = values.ReviewerUserID
	}
	now := formatTime(s.now().UTC())
	if _, err := tx.ExecContext(ctx, `INSERT INTO attempt_reviews
        (attempt_id, reviewer_name, comment, verdict, created_at, updated_at, reviewer_user_id)
        VALUES (?, ?, ?, ?, ?, ?, ?)
        ON CONFLICT(attempt_id) DO UPDATE SET reviewer_name = excluded.reviewer_name,
            comment = excluded.comment, verdict = excluded.verdict, updated_at = excluded.updated_at,
            reviewer_user_id = excluded.reviewer_user_id`,
		attemptID, values.ReviewerName, values.Comment, values.Verdict, now, now, reviewerID); err != nil {
		return Review{}, false, fmt.Errorf("gravar parecer: %w", err)
	}
	review, err := getReviewFrom(tx.QueryRowContext(ctx, reviewSelect+" WHERE attempt_id = ?", attemptID))
	if err != nil {
		return Review{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Review{}, false, fmt.Errorf("confirmar parecer: %w", err)
	}
	return review, created, nil
}

func (s *SQLiteStore) GetReview(ctx context.Context, attemptID string) (Review, error) {
	return s.getReview(ctx, "a.id = ?", attemptID)
}

func (s *SQLiteStore) GetReviewForAuthor(ctx context.Context, attemptID, authorID string) (Review, error) {
	if authorID == "" {
		return Review{}, ErrNotFound
	}
	return s.getReview(ctx, "a.id = ? AND a.author_user_id = ?", attemptID, authorID)
}

func (s *SQLiteStore) getReview(ctx context.Context, predicate string, parameters ...any) (Review, error) {
	var review Review
	var reviewer, comment, verdict, created, updated sql.NullString
	var reviewerID sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT a.id, r.reviewer_name, r.comment, r.verdict,
        r.created_at, r.updated_at, r.reviewer_user_id FROM attempts a
        JOIN challenges c ON c.id = a.challenge_id
        LEFT JOIN attempt_reviews r ON r.attempt_id = a.id WHERE c.class_id IS NULL AND `+predicate, parameters...).
		Scan(&review.AttemptID, &reviewer, &comment, &verdict, &created, &updated, &reviewerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Review{}, ErrNotFound
	}
	if err != nil {
		return Review{}, fmt.Errorf("consultar parecer: %w", err)
	}
	if !reviewer.Valid {
		return Review{}, ErrReviewNotFound
	}
	review.ReviewerName = reviewer.String
	review.ReviewerUserID = reviewerID.String
	review.Comment = comment.String
	review.Verdict = Verdict(verdict.String)
	review.CreatedAt, err = parseTime(created.String)
	if err != nil {
		return Review{}, err
	}
	review.UpdatedAt, err = parseTime(updated.String)
	if err != nil {
		return Review{}, err
	}
	return review, nil
}

func getReviewFrom(row rowScanner) (Review, error) {
	var review Review
	var verdict, created, updated string
	var reviewerID sql.NullString
	if err := row.Scan(&review.AttemptID, &review.ReviewerName, &review.Comment, &verdict, &created, &updated, &reviewerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Review{}, ErrReviewNotFound
		}
		return Review{}, fmt.Errorf("ler parecer: %w", err)
	}
	review.ReviewerUserID = reviewerID.String
	review.Verdict = Verdict(verdict)
	var err error
	review.CreatedAt, err = parseTime(created)
	if err != nil {
		return Review{}, err
	}
	review.UpdatedAt, err = parseTime(updated)
	if err != nil {
		return Review{}, err
	}
	return review, nil
}
