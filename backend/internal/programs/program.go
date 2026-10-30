package programs

import "time"

type Program struct {
	ID        string
	Name      string
	Source    string
	Inputs    []string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Summary struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Values struct {
	Name   string
	Source string
	Inputs []string
}
