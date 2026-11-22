package challenges_test

import (
	"path/filepath"
	"reflect"
	"testing"

	caminho "github.com/ppp16bit/tcc-project"
	"github.com/ppp16bit/tcc-project/backend/internal/attempts"
	"github.com/ppp16bit/tcc-project/backend/internal/challenges"
	"github.com/ppp16bit/tcc-project/backend/internal/database"
	"github.com/ppp16bit/tcc-project/backend/internal/execution"
)

func TestFixedCatalogSeedsOnceAndItsCasesAreSolvable(t *testing.T) {
	ctx := t.Context()
	db, err := database.OpenSQLite(ctx, filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := challenges.NewSQLite(db)
	if err := store.SeedDefaultCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	catalog, err := store.List(ctx, challenges.StatusActive, 20, 0)
	if err != nil || catalog.Total != 17 || len(catalog.Items) != 17 {
		t.Fatalf("catálogo=%+v, erro=%v", catalog, err)
	}
	evaluator := attempts.NewEvaluator(execution.NewService(func(event caminho.Event) (any, error) {
		return event.Category, nil
	}))
	for _, item := range catalog.Items {
		t.Run(item.Title, func(t *testing.T) {
			challenge, err := store.Get(ctx, item.ID)
			if err != nil {
				t.Fatal(err)
			}
			source := challenge.InitialSource
			if challenge.Title == "Triplo de um número" {
				source += "exiba valor * 3\n"
			}
			result, err := evaluator.Evaluate(ctx, source, challenge.TestCases, nil)
			if err != nil || result.State != attempts.StateCompleted || result.PassedCount != len(challenge.TestCases) {
				t.Fatalf("avaliação=%+v, erro=%v", result, err)
			}
		})
	}
	if err := store.SeedDefaultCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	again, err := store.List(ctx, challenges.StatusActive, 20, 0)
	if err != nil || !reflect.DeepEqual(again, catalog) {
		t.Fatalf("o segundo carregamento alterou o catálogo: %+v, %v", again, err)
	}
}
