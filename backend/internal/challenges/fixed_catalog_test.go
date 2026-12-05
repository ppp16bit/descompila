package challenges_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/database"
)

func TestFixedCatalogPublishesThirtyChallengesInLearningOrder(t *testing.T) {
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
	catalog, err := store.List(ctx, challenges.StatusActive, 100, 0)
	if err != nil || catalog.Total != 30 || len(catalog.Items) != 30 {
		t.Fatalf("active catalog: %+v, %v", catalog, err)
	}
	if catalog.Items[0].Title != "Olá, mundo!" {
		t.Fatalf("first challenge: %q", catalog.Items[0].Title)
	}
	levels := []challenges.Difficulty{challenges.DifficultyEasy, challenges.DifficultyMedium, challenges.DifficultyHard}
	for index, item := range catalog.Items {
		challenge, err := store.Get(ctx, item.ID)
		if err != nil {
			t.Fatal(err)
		}
		wantExamples := 2
		if index == 0 {
			wantExamples = 1
		}
		if item.Difficulty != levels[index/10] || challenge.Difficulty != item.Difficulty || challenge.Visualization != index+1 {
			t.Fatalf("challenge %d out of order: %+v", index+1, item)
		}
		if public := challenge.PublicCases(); len(public) != wantExamples || len(challenge.Examples) != wantExamples || item.TestCaseCount != wantExamples ||
			index > 0 && len(challenge.TestCases) < wantExamples+2 {
			t.Fatalf("challenge %d has inconsistent example or test counts", index+1)
		}
		if index > 0 {
			if challenge.Examples[0].Description == challenge.Examples[1].Description {
				t.Fatalf("challenge %d repeats the same example explanation", index+1)
			}
			for i, example := range challenge.PublicCases() {
				values := append(append([]string{}, example.Inputs...), strings.Split(strings.TrimSuffix(example.ExpectedOutput, "\n"), "\n")...)
				for _, value := range values {
					if !strings.Contains(challenge.Examples[i].Description, "«"+value+"»") {
						t.Fatalf("challenge %d example %d omits %q", index+1, i+1, value)
					}
				}
			}
		}
	}
	if err := store.SyncFixedCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	again, err := store.List(ctx, challenges.StatusActive, 100, 0)
	if err != nil || !reflect.DeepEqual(again, catalog) {
		t.Fatalf("resync changed catalog: %+v, %v", again, err)
	}
}
