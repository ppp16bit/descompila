package challenges_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/attempts"
	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/database"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	caminho "github.com/ppp16bit/descompila/caminho"
)

func TestFixedCatalogSyncIsIdempotentAndItsCasesAreSolvable(t *testing.T) {
	data, err := os.ReadFile("fixed_catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct {
		Key        string
		Title      string
		Status     challenges.Status
		Difficulty challenges.Difficulty
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	active := make(map[string]string)
	levels := map[challenges.Difficulty]int{}
	for _, entry := range entries {
		if entry.Status == challenges.StatusActive {
			active[entry.Title] = entry.Key
			levels[entry.Difficulty]++
		}
	}
	if levels[challenges.DifficultyEasy] != 8 || levels[challenges.DifficultyMedium] != 6 || levels[challenges.DifficultyHard] != 3 {
		t.Fatalf("unexpected challenge distribution: %+v", levels)
	}

	ctx := t.Context()
	db, err := database.OpenSQLite(ctx, filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := challenges.NewSQLite(db)
	if err := store.SyncFixedCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	catalog, err := store.List(ctx, challenges.StatusActive, len(entries), 0)
	if err != nil || catalog.Total != len(active) || len(catalog.Items) != len(active) {
		t.Fatalf("catálogo=%+v, erro=%v", catalog, err)
	}
	evaluator := attempts.NewEvaluator(execution.NewService(func(event caminho.Event) (any, error) {
		return event.Category, nil
	}))
	for _, item := range catalog.Items {
		t.Run(item.Title, func(t *testing.T) {
			key, ok := active[item.Title]
			if !ok {
				t.Fatal("desafio fora do catálogo ativo", item.Title)
			}
			challenge, err := store.Get(ctx, item.ID)
			if err != nil {
				t.Fatal(err)
			}
			if challenge.Difficulty != item.Difficulty {
				t.Fatalf("list and detail have different difficulty: %q, %q", item.Difficulty, challenge.Difficulty)
			}
			source := challenge.InitialSource
			if key == "triple" {
				source += "exiba valor * 3\n"
			}
			result, err := evaluator.Evaluate(ctx, source, challenge.TestCases, nil)
			if err != nil || result.State != attempts.StateCompleted || result.PassedCount != len(challenge.TestCases) {
				t.Fatalf("avaliação=%+v, erro=%v", result, err)
			}
		})
	}
	if err := store.SyncFixedCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	again, err := store.List(ctx, challenges.StatusActive, len(entries), 0)
	if err != nil || !reflect.DeepEqual(again, catalog) {
		t.Fatalf("o segundo carregamento alterou o catálogo: %+v, %v", again, err)
	}
}
