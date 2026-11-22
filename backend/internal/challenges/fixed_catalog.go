package challenges

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
)

//go:embed fixed_catalog.json
var fixedCatalog []byte

// SeedDefaultCatalog gives a new database the built-in exercises. Existing
// catalog records retain their IDs, cases, and status.
func (s *SQLiteStore) SeedDefaultCatalog(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM challenges WHERE class_id IS NULL)").Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	var values []Values
	if err := json.Unmarshal(fixedCatalog, &values); err != nil {
		return fmt.Errorf("decode default challenge catalog: %w", err)
	}
	if len(values) == 0 {
		return errors.New("default challenge catalog is empty")
	}
	now := s.now()
	for _, exercise := range values {
		id, err := newID()
		if err != nil {
			return err
		}
		if err := insertChallenge(ctx, tx, id, exercise, now); err != nil {
			return fmt.Errorf("seed challenge %q: %w", exercise.Title, err)
		}
	}
	return tx.Commit()
}
