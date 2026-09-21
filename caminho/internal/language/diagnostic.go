package language

import "fmt"

// Diagnostic describes a problem found in the source code.
// Line and Column use one-based positions to match what the student sees in the
// editor.
type Diagnostic struct {
	Message string
	Line    int
	Column  int
}

// Error formats the diagnostic as a display-ready message.
func (d Diagnostic) Error() string {
	return fmt.Sprintf("Erro na linha %d, coluna %d: %s", d.Line, d.Column, d.Message)
}
