package challenges

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/execution"
)

//go:embed fixed_catalog.json
var fixedCatalog []byte

type catalogEntry struct {
	Key    string `json:"key"`
	Status Status `json:"status"`
	Values
}

// SyncFixedCatalog publishes the embedded definitions, retaining the IDs used
// by existing attempts. Archived entries remain available for history.
func (s *SQLiteStore) SyncFixedCatalog(ctx context.Context) error {
	return s.syncCatalog(ctx, fixedCatalog)
}

func (s *SQLiteStore) syncCatalog(ctx context.Context, data []byte) error {
	var entries []catalogEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("decode fixed catalog: %w", err)
	}
	if len(entries) == 0 {
		return errors.New("fixed catalog is empty")
	}
	keys := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if err := entry.validate(); err != nil {
			return fmt.Errorf("validate catalog entry %q: %w", entry.Key, err)
		}
		if _, exists := keys[entry.Key]; exists {
			return fmt.Errorf("duplicate catalog key %q", entry.Key)
		}
		keys[entry.Key] = struct{}{}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.now()
	active := []any{StatusArchived, formatTime(now), StatusActive}
	var placeholders []string
	for _, entry := range entries {
		if err := syncCatalogEntry(ctx, tx, entry, now); err != nil {
			return fmt.Errorf("sync catalog entry %q: %w", entry.Key, err)
		}
		if entry.Status == StatusActive {
			active = append(active, entry.Key)
			placeholders = append(placeholders, "?")
		}
	}
	where := ""
	if len(placeholders) > 0 {
		where = " AND (catalog_key IS NULL OR catalog_key NOT IN (" + strings.Join(placeholders, ",") + "))"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE challenges SET status = ?, updated_at = ?
        WHERE catalog_visible = 1 AND status = ?`+where, active...); err != nil {
		return fmt.Errorf("archive retired challenges: %w", err)
	}
	return tx.Commit()
}

func (entry catalogEntry) validate() error {
	if entry.Key == "" || entry.Key != strings.TrimSpace(entry.Key) {
		return errors.New("key must be nonempty and have no surrounding whitespace")
	}
	if strings.TrimSpace(entry.Title) == "" || len(entry.TestCases) == 0 {
		return errors.New("title and at least one test case are required")
	}
	if entry.Status != StatusActive && entry.Status != StatusArchived {
		return errors.New("status must be active or archived")
	}
	if entry.Difficulty != DifficultyEasy && entry.Difficulty != DifficultyMedium && entry.Difficulty != DifficultyHard {
		return errors.New("difficulty must be easy, medium or hard")
	}
	if len(entry.InitialSource) > execution.MaxSourceBytes {
		return errors.New("initial source exceeds the execution limit")
	}
	if entry.TestCases[0].Hidden {
		return errors.New("at least one public example must precede hidden cases")
	}
	hidden := false
	for index, testCase := range entry.TestCases {
		if hidden && !testCase.Hidden {
			return errors.New("public examples must precede all hidden cases")
		}
		hidden = hidden || testCase.Hidden
		if err := execution.ValidateInputs(testCase.Inputs); err != nil {
			return fmt.Errorf("test case %d: %w", index+1, err)
		}
		if len(testCase.ExpectedOutput) >= execution.MaxOutputBytes {
			return fmt.Errorf("test case %d exceeds the output limit", index+1)
		}
	}
	return nil
}

func visualizationNumber(key string) int {
	if key == "hello" {
		return 1
	}
	suffix, matches := strings.CutPrefix(key, "lesson-")
	if matches {
		if number, err := strconv.Atoi(suffix); err == nil && number >= 2 && number <= 30 {
			return number
		}
	}
	return 0
}

func syncCatalogEntry(ctx context.Context, tx *sql.Tx, entry catalogEntry, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO challenge_catalog_templates (key, seed_title, position)
        VALUES (?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM challenge_catalog_templates))
        ON CONFLICT(key) DO UPDATE SET position = excluded.position WHERE position IS NULL`, entry.Key, entry.Title); err != nil {
		return err
	}
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM challenges WHERE catalog_key = ? AND catalog_visible = 1
        ORDER BY created_at, id LIMIT 1`, entry.Key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		id, err = newID()
		if err != nil {
			return err
		}
		return insertChallenge(ctx, tx, id, entry.Values, entry.Status, entry.Key, now)
	}
	if err != nil {
		return err
	}
	current, err := ReadSnapshot(ctx, tx, id)
	if err != nil {
		return err
	}
	casesMatch := slices.EqualFunc(current.TestCases, entry.TestCases, func(previous, next TestCase) bool {
		return previous.Hidden == next.Hidden && previous.ExpectedOutput == next.ExpectedOutput && slices.Equal(previous.Inputs, next.Inputs)
	})
	if !casesMatch || current.Title != entry.Title || current.Difficulty != entry.Difficulty || current.Description != entry.Description ||
		current.InitialSource != entry.InitialSource || current.Status != entry.Status {
		if _, err := tx.ExecContext(ctx, `UPDATE challenges SET title = ?, difficulty = ?, description = ?, initial_source = ?,
            status = ?, updated_at = ? WHERE id = ?`, entry.Title, entry.Difficulty, entry.Description, entry.InitialSource,
			entry.Status, formatTime(now), id); err != nil {
			return err
		}
	}
	if !casesMatch {
		if err := replaceTestCases(ctx, tx, id, entry.TestCases); err != nil {
			return err
		}
	}
	// Older imports could create several records for the same key. Keep their history.
	_, err = tx.ExecContext(ctx, `UPDATE challenges SET status = ?, updated_at = ?
        WHERE catalog_key = ? AND catalog_visible = 1 AND id <> ? AND status = ?`, StatusArchived,
		formatTime(now), entry.Key, id, StatusActive)
	return err
}
