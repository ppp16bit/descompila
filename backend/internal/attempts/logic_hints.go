package attempts

import (
	"fmt"
	"slices"
	"sort"

	"github.com/ppp16bit/descompila/backend/internal/challenges"
	"github.com/ppp16bit/descompila/backend/internal/execution"
)

type decisionPosition struct{ line, column int }

type decisionOutcome struct {
	value bool
	mixed bool
}

type decisionEvidence struct {
	value bool
	seen  int
	mixed bool
}

// Hints describe only observed behavior. A repeated decision may be intentional,
// so a wrong output alone never makes the condition an error.
func addLogicHints(results []CaseResult, cases []challenges.TestCase, observations [][]execution.DecisionObservation) {
	var eligible []int
	var wrong bool
	for index, result := range results {
		if cases[index].Hidden {
			continue
		}
		if result.Status == CasePassed || result.Status == CaseWrongOutput {
			eligible = append(eligible, index)
		}
		wrong = wrong || result.Status == CaseWrongOutput && result.FirstDifference != nil && result.FirstDifference.Kind != "line_break"
	}
	if !wrong || len(eligible) < 2 {
		return
	}
	var differentInputs bool
	for _, index := range eligible[1:] {
		if !slices.Equal(cases[index].Inputs, cases[eligible[0]].Inputs) {
			differentInputs = true
			break
		}
	}
	if !differentInputs {
		return
	}

	evidence := make(map[decisionPosition]decisionEvidence)
	for _, index := range eligible {
		perCase := make(map[decisionPosition]decisionOutcome)
		for _, observed := range observations[index] {
			if observed.Line <= 0 {
				continue
			}
			position := decisionPosition{observed.Line, observed.Column}
			outcome, seen := perCase[position]
			if seen && outcome.value != observed.Result {
				outcome.mixed = true
			} else if !seen {
				outcome.value = observed.Result
			}
			perCase[position] = outcome
		}
		for position, outcome := range perCase {
			current := evidence[position]
			if current.seen > 0 && current.value != outcome.value {
				current.mixed = true
			}
			if outcome.mixed {
				current.mixed = true
			}
			if current.seen == 0 {
				current.value = outcome.value
			}
			current.seen++
			evidence[position] = current
		}
	}

	positions := make([]decisionPosition, 0, len(evidence))
	for position, current := range evidence {
		if current.seen == len(eligible) && !current.mixed {
			positions = append(positions, position)
		}
	}
	sort.Slice(positions, func(i, j int) bool {
		if positions[i].line != positions[j].line {
			return positions[i].line < positions[j].line
		}
		return positions[i].column < positions[j].column
	})
	const maxHints = 2
	var hints []LogicHint
	for _, position := range positions[:min(len(positions), maxHints)] {
		outcome := "falso"
		if evidence[position].value {
			outcome = "verdadeiro"
		}
		hints = append(hints, LogicHint{Code: "same_decision_outcome", Line: position.line,
			Message: fmt.Sprintf("Nos %d casos executados, a condição da linha %d deu sempre %s, inclusive com entradas diferentes. Se você esperava caminhos diferentes, confira os valores e a comparação dessa linha.", len(eligible), position.line, outcome)})
	}
	for index := range results {
		if !cases[index].Hidden && results[index].Status == CaseWrongOutput && results[index].FirstDifference != nil && results[index].FirstDifference.Kind != "line_break" {
			results[index].LogicHints = slices.Clone(hints)
		}
	}
}
