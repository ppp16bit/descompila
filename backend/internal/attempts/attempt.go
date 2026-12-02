package attempts

import (
	"time"

	"github.com/ppp16bit/descompila/backend/internal/challenges"
)

type State string

const (
	StateRunning     State = "running"
	StateCompleted   State = "completed"
	StateInterrupted State = "interrupted"
	StateFailed      State = "failed"
)

type Verdict string

const (
	VerdictApproved      Verdict = "approved"
	VerdictNeedsRevision Verdict = "needs_revision"
)

type Review struct {
	AttemptID      string
	ReviewerName   string
	ReviewerUserID string
	Comment        string
	Verdict        Verdict
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type ReviewValues struct {
	ReviewerName   string
	ReviewerUserID string
	Comment        string
	Verdict        Verdict
}

type CaseStatus string

const (
	CasePassed         CaseStatus = "passed"
	CaseWrongOutput    CaseStatus = "wrong_output"
	CaseExecutionError CaseStatus = "execution_error"
	CaseLimitExceeded  CaseStatus = "limit_exceeded"
	CaseCancelled      CaseStatus = "cancelled"
	CaseNotRun         CaseStatus = "not_run"
)

type Diagnostic struct {
	Message string `json:"message"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
}

type PublicError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type OutputDifference struct {
	Line     int    `json:"line"`
	Kind     string `json:"kind"`
	Expected string `json:"expected"`
	Received string `json:"received"`
}

type LogicHint struct {
	Code    string `json:"code"`
	Line    int    `json:"line"`
	Message string `json:"message"`
}

type CaseResult struct {
	Index                int               `json:"index"`
	Status               CaseStatus        `json:"status"`
	Output               string            `json:"output"`
	FirstDifference      *OutputDifference `json:"firstDifference,omitempty"`
	LogicHints           []LogicHint       `json:"logicHints,omitempty"`
	LexicalDiagnostics   []Diagnostic      `json:"lexicalDiagnostics"`
	SyntacticDiagnostics []Diagnostic      `json:"syntacticDiagnostics"`
	SemanticDiagnostics  []Diagnostic      `json:"semanticDiagnostics"`
	RuntimeDiagnostics   []Diagnostic      `json:"runtimeDiagnostics"`
	Started              bool              `json:"started"`
	Succeeded            bool              `json:"succeeded"`
	Cancelled            bool              `json:"cancelled"`
	InputsConsumed       int               `json:"inputsConsumed"`
	InputsRemaining      int               `json:"inputsRemaining"`
	Error                *PublicError      `json:"error,omitempty"`
}

// Author is a snapshot supplied by trusted server infrastructure, never by the
// request payload. Name is retained even if the account profile changes later.
type Author struct {
	UserID string
	Name   string
}

type Attempt struct {
	ID                 string
	Author             *Author
	ChallengeID        string
	Source             string
	Snapshot           challenges.Challenge
	State              State
	Results            []CaseResult
	PassedCount        int
	TotalCount         int
	InterruptionReason string
	CreatedAt          time.Time
	CompletedAt        *time.Time
	Review             *Review
}

type Summary struct {
	ID                 string
	Author             *Author
	ChallengeID        string
	State              State
	PassedCount        int
	TotalCount         int
	InterruptionReason string
	CreatedAt          time.Time
	CompletedAt        *time.Time
}

type Completion struct {
	State              State
	Results            []CaseResult
	PassedCount        int
	InterruptionReason string
}
