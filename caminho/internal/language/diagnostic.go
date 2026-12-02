package language

import "fmt"

// Diagnostic describes a problem found in the source code.
// Line and Column use one-based positions to match what the student sees in the
// editor.
type Diagnostic struct {
	Message string
	Line    int
	Column  int
	Hint    *DiagnosticHint `json:"hint,omitempty"`
}

// Error formats the diagnostic as a display-ready message.
func (d Diagnostic) Error() string {
	return fmt.Sprintf("Erro na linha %d, coluna %d: %s", d.Line, d.Column, d.Message)
}

// DiagnosticHint is an optional explanation for a source diagnostic in the editor.
type DiagnosticHint struct {
	Code    string
	Message string
	Example string
}

// SourceDiagnostic pairs a static diagnostic with its editor hint, when available.
type SourceDiagnostic struct {
	Diagnostic
	Hint *DiagnosticHint
}

type diagnosticHints map[Diagnostic]DiagnosticHint

func (hints diagnosticHints) record(issue Diagnostic, hint DiagnosticHint) {
	if hints != nil && hint.Code != "" {
		hints[issue] = hint
	}
}

func sourceDiagnostics(issues []Diagnostic, hints diagnosticHints) []SourceDiagnostic {
	result := make([]SourceDiagnostic, len(issues))
	for index, issue := range issues {
		result[index] = SourceDiagnostic{Diagnostic: issue}
		if hint, found := hints[issue]; found {
			result[index].Hint = &hint
		}
	}
	return result
}
