package progress

import "github.com/ppp16bit/tcc-project/backend/internal/challenges"

type Counts struct {
	AttemptCount             int `json:"attemptCount"`
	CompletedAttemptCount    int `json:"completedAttemptCount"`
	PassedAttemptCount       int `json:"passedAttemptCount"`
	ApprovedReviewCount      int `json:"approvedReviewCount"`
	NeedsRevisionReviewCount int `json:"needsRevisionReviewCount"`
}

type Summary struct {
	ChallengeCount       int    `json:"challengeCount"`
	SolvedChallengeCount int    `json:"solvedChallengeCount"`
	Counts               Counts `json:"counts"`
}

type Challenge struct {
	ID     string            `json:"challengeId"`
	Title  string            `json:"title"`
	Status challenges.Status `json:"status"`
	Solved bool              `json:"solved"`
	Counts Counts            `json:"counts"`
}

type PersonalPage struct {
	Summary Summary     `json:"summary"`
	Items   []Challenge `json:"items"`
	Limit   int         `json:"limit"`
	Offset  int         `json:"offset"`
}
