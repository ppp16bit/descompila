package challenges

import "time"

type Status string
type Difficulty string

const (
	StatusActive     Status     = "active"
	StatusArchived   Status     = "archived"
	DifficultyEasy   Difficulty = "easy"
	DifficultyMedium Difficulty = "medium"
	DifficultyHard   Difficulty = "hard"
)

type TestCase struct {
	Inputs         []string
	ExpectedOutput string
	Hidden         bool `json:",omitempty"`
}

type Values struct {
	Title         string
	Difficulty    Difficulty
	Description   string
	InitialSource string
	TestCases     []TestCase
}

type Challenge struct {
	ID            string
	Title         string
	Difficulty    Difficulty
	Description   string
	InitialSource string
	Status        Status
	TestCases     []TestCase
	Visualization int                  `json:",omitempty"`
	Examples      []ExampleExplanation `json:",omitempty"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// PublicCases keeps hidden validation inputs on the server.
func (c Challenge) PublicCases() []TestCase {
	cases := make([]TestCase, 0, len(c.TestCases))
	for _, item := range c.TestCases {
		if !item.Hidden {
			cases = append(cases, item)
		}
	}
	return cases
}

type Page struct {
	Items []Summary
	Total int
}

type Summary struct {
	ID            string
	Title         string
	Difficulty    Difficulty
	Status        Status
	TestCaseCount int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}
