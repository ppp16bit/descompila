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
	Examples      []ExampleExplanation `json:",omitempty"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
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
