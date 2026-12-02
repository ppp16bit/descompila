package progress

import "github.com/ppp16bit/descompila/backend/internal/challenges"

type Counts struct {
	AttemptCount             int `json:"attemptCount"`
	CompletedAttemptCount    int `json:"completedAttemptCount"`
	PassedAttemptCount       int `json:"passedAttemptCount"`
	ApprovedReviewCount      int `json:"approvedReviewCount"`
	NeedsRevisionReviewCount int `json:"needsRevisionReviewCount"`
}

type Summary struct {
	ChallengeCount       int               `json:"challengeCount"`
	SolvedChallengeCount int               `json:"solvedChallengeCount"`
	ByDifficulty         DifficultySummary `json:"byDifficulty"`
	Counts               Counts            `json:"counts"`
}

type DifficultyCounts struct {
	Total  int `json:"total"`
	Solved int `json:"solved"`
}

type DifficultySummary struct {
	Easy   DifficultyCounts `json:"easy"`
	Medium DifficultyCounts `json:"medium"`
	Hard   DifficultyCounts `json:"hard"`
}

type Challenge struct {
	ID         string                `json:"challengeId"`
	Title      string                `json:"title"`
	Status     challenges.Status     `json:"status"`
	Difficulty challenges.Difficulty `json:"difficulty"`
	Solved     bool                  `json:"solved"`
	Counts     Counts                `json:"counts"`
}

type PersonalPage struct {
	Summary Summary     `json:"summary"`
	Items   []Challenge `json:"items"`
	Limit   int         `json:"limit"`
	Offset  int         `json:"offset"`
}
