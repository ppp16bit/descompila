// Package caminho exposes source execution without exposing the compiler or AST.
// Callbacks are synchronous and must cooperate with context cancellation.
package caminho

import (
	"context"

	"github.com/ppp16bit/descompila/caminho/internal/language"
)

// Execution boundary types retain the identity and behavior of the interpreter types.
type (
	Host                       = language.Host
	InputRequest               = language.InputRequest
	Diagnostic                 = language.Diagnostic
	HostError                  = language.HostError
	SourcePosition             = language.SourcePosition
	TypeName                   = language.TypeName
	Value                      = language.Value
	EventCategory              = language.EventCategory
	Event                      = language.Event
	DeclarationEventData       = language.DeclarationEventData
	AssignmentEventData        = language.AssignmentEventData
	ReadRequestEventData       = language.ReadRequestEventData
	ReadEventData              = language.ReadEventData
	DecisionBranch             = language.DecisionBranch
	DecisionConditionEventData = language.DecisionConditionEventData
	DecisionBranchEventData    = language.DecisionBranchEventData
	LoopKind                   = language.LoopKind
	ForDirection               = language.ForDirection
	ForRangeEventData          = language.ForRangeEventData
	LoopExitReason             = language.LoopExitReason
	LoopConditionEventData     = language.LoopConditionEventData
	LoopIterationEventData     = language.LoopIterationEventData
	ForIteratorEventData       = language.ForIteratorEventData
	LoopBreakEventData         = language.LoopBreakEventData
	LoopExitEventData          = language.LoopExitEventData
	OperationEventData         = language.OperationEventData
	ShortCircuitEventData      = language.ShortCircuitEventData
	OutputEventData            = language.OutputEventData
	FailureEventData           = language.FailureEventData
)

const (
	EventExecutionStarted  = language.EventExecutionStarted
	EventExecutionFinished = language.EventExecutionFinished
	EventDeclaration       = language.EventDeclaration
	EventAssignment        = language.EventAssignment
	EventReadRequested     = language.EventReadRequested
	EventReadCompleted     = language.EventReadCompleted
	EventDecisionCondition = language.EventDecisionCondition
	EventDecisionBranch    = language.EventDecisionBranch
	EventForRange          = language.EventForRange
	EventLoopCondition     = language.EventLoopCondition
	EventLoopIteration     = language.EventLoopIteration
	EventLoopBreak         = language.EventLoopBreak
	EventLoopExit          = language.EventLoopExit
	EventUnaryOperation    = language.EventUnaryOperation
	EventBinaryOperation   = language.EventBinaryOperation
	EventShortCircuit      = language.EventShortCircuit
	EventOutput            = language.EventOutput
	EventRuntimeError      = language.EventRuntimeError
	EventCancelled         = language.EventCancelled
	DecisionBranchIf       = language.DecisionBranchIf
	DecisionBranchElseIf   = language.DecisionBranchElseIf
	DecisionBranchElse     = language.DecisionBranchElse
	DecisionBranchNone     = language.DecisionBranchNone
	LoopKindWhile          = language.LoopKindWhile
	LoopKindRepeat         = language.LoopKindRepeat
	LoopKindFor            = language.LoopKindFor
	ForDirectionIncreasing = language.ForDirectionIncreasing
	ForDirectionDecreasing = language.ForDirectionDecreasing
	LoopExitConditionFalse = language.LoopExitConditionFalse
	LoopExitBreak          = language.LoopExitBreak
	LoopExitRangeComplete  = language.LoopExitRangeComplete
	TypeNumber             = language.TypeNumber
	TypeText               = language.TypeText
	TypeLogical            = language.TypeLogical
)

// Missing callback errors retain their identity for errors.Is.
var (
	ErrReadCallbackMissing  = language.ErrReadCallbackMissing
	ErrWriteCallbackMissing = language.ErrWriteCallbackMissing
	ErrStepLimit            = language.ErrStepLimit
	ErrTextLimit            = language.ErrTextLimit
)

// ExecutionResult preserves execution diagnostics, errors and state, without AST.
// Err is reserved for host failures and cancellation, not language diagnostics.
type ExecutionResult struct {
	LexicalDiagnostics   []Diagnostic
	SyntacticDiagnostics []Diagnostic
	SemanticDiagnostics  []Diagnostic
	RuntimeDiagnostics   []Diagnostic
	Err                  error
	Cancelled            bool
	Started              bool
}

// Succeeded reports whether validation and execution completed successfully.
func (r ExecutionResult) Succeeded() bool {
	return r.internalResult().Succeeded()
}

func (r ExecutionResult) internalResult() language.ExecutionResult {
	return language.ExecutionResult{
		LexicalDiagnostics:   r.LexicalDiagnostics,
		SyntacticDiagnostics: r.SyntacticDiagnostics,
		SemanticDiagnostics:  r.SemanticDiagnostics,
		RuntimeDiagnostics:   r.RuntimeDiagnostics,
		Err:                  r.Err, Cancelled: r.Cancelled, Started: r.Started,
	}
}

// Run validates and executes source using the existing language pipeline.
// Invalid source invokes no callbacks. A nil context means context.Background.
// Read returns input without a transport newline; Write receives output including
// its newline. Emit is optional. Callback errors preserve errors.Is/errors.As.
// Cancellation is cooperative during execution, not during source analysis.
func Run(ctx context.Context, source string, host Host) ExecutionResult {
	r := language.Run(ctx, source, host)
	return ExecutionResult{
		LexicalDiagnostics:   r.LexicalDiagnostics,
		SyntacticDiagnostics: r.SyntacticDiagnostics,
		SemanticDiagnostics:  r.SemanticDiagnostics,
		RuntimeDiagnostics:   r.RuntimeDiagnostics,
		Err:                  r.Err, Cancelled: r.Cancelled, Started: r.Started,
	}
}
