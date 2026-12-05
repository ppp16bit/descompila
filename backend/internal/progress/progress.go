package progress

type Summary struct {
	ChallengeCount       int               `json:"challengeCount"`
	SolvedChallengeCount int               `json:"solvedChallengeCount"`
	ByDifficulty         DifficultySummary `json:"byDifficulty"`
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
