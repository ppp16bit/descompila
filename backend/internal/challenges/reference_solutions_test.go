package challenges_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/execution"
	caminho "github.com/ppp16bit/descompila/caminho"
)

func TestLearningCatalogReferenceSolutions(t *testing.T) {
	data, err := os.ReadFile("fixed_catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog []struct {
		Key    string
		Status challenges.Status
		challenges.Values
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	if len(catalog) != 30 {
		t.Fatalf("got %d challenges, want 30", len(catalog))
	}
	runner := execution.NewService(func(event caminho.Event) (any, error) { return event.Category, nil })
	levels := []challenges.Difficulty{challenges.DifficultyEasy, challenges.DifficultyMedium, challenges.DifficultyHard}
	for index, lesson := range catalog {
		t.Run(lesson.Key, func(t *testing.T) {
			if lesson.Status != challenges.StatusActive || lesson.Difficulty != levels[index/10] {
				t.Fatalf("lesson %d: got %s/%s", index+1, lesson.Status, lesson.Difficulty)
			}
			wantKey := fmt.Sprintf("lesson-%02d", index+1)
			wantPublic, wantHidden := 2, 3
			if index == 0 {
				wantKey = "hello"
				wantPublic, wantHidden = 1, 0
				if lesson.Title != "Olá, mundo!" {
					t.Fatalf("opening challenge title = %q", lesson.Title)
				}
			}
			if lesson.Key != wantKey || len(lesson.TestCases) != wantPublic+wantHidden {
				t.Fatalf("got %q with %d cases, want %q with %d cases", lesson.Key, len(lesson.TestCases), wantKey, wantPublic+wantHidden)
			}
			source, err := os.ReadFile(filepath.Join("testdata", "catalog", lesson.Key+".cam"))
			if err != nil {
				t.Fatal(err)
			}
			seenInputs := make(map[string]bool, len(lesson.TestCases))
			for caseIndex, example := range lesson.TestCases {
				if example.Hidden != (caseIndex >= wantPublic) {
					t.Fatalf("unexpected visibility for case %d", caseIndex+1)
				}
				inputs, err := json.Marshal(example.Inputs)
				if err != nil {
					t.Fatal(err)
				}
				if seenInputs[string(inputs)] {
					t.Fatalf("repeated inputs in case %d: %s", caseIndex+1, inputs)
				}
				seenInputs[string(inputs)] = true
				result := runner.Execute(t.Context(), string(source), example.Inputs)
				if !result.Language.Succeeded() {
					t.Fatalf("case %d failed: %+v", caseIndex+1, result.Language)
				}
				if result.Output != example.ExpectedOutput || result.InputsRemaining != 0 {
					t.Fatalf("case %d: output=%q, want %q, unused inputs=%d", caseIndex+1, result.Output, example.ExpectedOutput, result.InputsRemaining)
				}
			}
		})
	}
}
