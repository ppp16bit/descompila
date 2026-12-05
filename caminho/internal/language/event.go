package language

// EventCategory identifies a structured execution event.
type EventCategory string

const (
	EventExecutionStarted  EventCategory = "execution_started"
	EventExecutionFinished EventCategory = "execution_finished"
	EventDeclaration       EventCategory = "declaration"
	EventAssignment        EventCategory = "assignment"
	EventReadRequested     EventCategory = "read_requested"
	EventReadCompleted     EventCategory = "read_completed"
	EventDecisionCondition EventCategory = "decision_condition"
	EventDecisionBranch    EventCategory = "decision_branch"
	EventForRange          EventCategory = "for_range"
	EventLoopCondition     EventCategory = "loop_condition"
	EventLoopIteration     EventCategory = "loop_iteration"
	EventLoopBreak         EventCategory = "loop_break"
	EventLoopExit          EventCategory = "loop_exit"
	EventUnaryOperation    EventCategory = "unary_operation"
	EventBinaryOperation   EventCategory = "binary_operation"
	EventShortCircuit      EventCategory = "short_circuit"
	EventElementRead       EventCategory = "element_read"
	EventElementWrite      EventCategory = "element_write"
	EventChoice            EventCategory = "choice"
	EventFunctionCall      EventCategory = "function_call"
	EventFunctionReturn    EventCategory = "function_return"
	EventOutput            EventCategory = "output"
	EventRuntimeError      EventCategory = "runtime_error"
	EventCancelled         EventCategory = "cancelled"
)

// Event carries exactly one category-specific payload. Values are copied into
// events so later assignments cannot change an already delivered explanation.
type Event struct {
	// ScopePath contains the active lexical scope IDs from outermost to
	// innermost. IDs are positive and unique within each execution.
	ScopePath []int
	// BindingScope and CanonicalName identify the variable affected by
	// the event, including bindings declared in an enclosing scope.
	BindingScope  int
	CanonicalName string

	Category      EventCategory
	Position      SourcePosition
	Declaration   *DeclarationEventData
	Assignment    *AssignmentEventData
	ReadRequest   *ReadRequestEventData
	Read          *ReadEventData
	Condition     *DecisionConditionEventData
	Decision      *DecisionBranchEventData
	ForRange      *ForRangeEventData
	LoopCondition *LoopConditionEventData
	LoopIteration *LoopIterationEventData
	LoopBreak     *LoopBreakEventData
	LoopExit      *LoopExitEventData
	Operation     *OperationEventData
	ShortCircuit  *ShortCircuitEventData
	Element       *ElementEventData
	Choice        *ChoiceEventData
	Function      *FunctionEventData
	Output        *OutputEventData
	Failure       *FailureEventData
}

type DeclarationEventData struct {
	Dimensions    []int64
	Name          string
	CanonicalName string
	Type          TypeName
	Initialized   bool
	Value         *Value
}

type AssignmentEventData struct {
	Name          string
	CanonicalName string
	PreviousValue *Value
	NewValue      Value
}

type ReadRequestEventData struct {
	Indices       []int64
	Name          string
	CanonicalName string
	Type          TypeName
}

type ReadEventData struct {
	Indices               []int64
	Name                  string
	CanonicalName         string
	Type                  TypeName
	Input                 string
	Value                 Value
	PreviouslyInitialized bool
	PreviousValue         *Value
}

// DecisionBranch identifies a source-language branch. ElseIfIndex is
// one-based for DecisionBranchElseIf and zero for the other values.
type DecisionBranch string

const (
	DecisionBranchIf     DecisionBranch = "se"
	DecisionBranchElseIf DecisionBranch = "senao se"
	DecisionBranchElse   DecisionBranch = "senao"
	DecisionBranchNone   DecisionBranch = "nenhum"
)

type DecisionConditionEventData struct {
	DecisionPosition SourcePosition
	Branch           DecisionBranch
	ElseIfIndex      int
	Result           bool
}

type DecisionBranchEventData struct {
	DecisionPosition SourcePosition
	Branch           DecisionBranch
	ElseIfIndex      int
}

// LoopKind identifies the source-language repetition command.
type LoopKind string

const (
	LoopKindWhile  LoopKind = "enquanto"
	LoopKindRepeat LoopKind = "repita"
	LoopKindFor    LoopKind = "para"
)

// ForDirection describes the automatic direction selected from the evaluated
// inclusive bounds.
type ForDirection string

const (
	ForDirectionIncreasing ForDirection = "crescente"
	ForDirectionDecreasing ForDirection = "decrescente"
)

type ForRangeEventData struct {
	Loop              LoopKind
	LoopPosition      SourcePosition
	IteratorName      string
	IteratorCanonical string
	StartPosition     SourcePosition
	EndPosition       SourcePosition
	Start             Value
	End               Value
	Step              Value
	Direction         ForDirection
}

// LoopExitReason distinguishes successful loop exits. Errors and cancellation
// do not emit LoopExit.
type LoopExitReason string

const (
	LoopExitConditionFalse LoopExitReason = "condicao_falsa"
	LoopExitBreak          LoopExitReason = "pare"
	LoopExitRangeComplete  LoopExitReason = "intervalo_concluido"
)

type LoopConditionEventData struct {
	Loop                LoopKind
	LoopPosition        SourcePosition
	ConditionEvaluation int
	Result              bool
}

type LoopIterationEventData struct {
	Loop         LoopKind
	LoopPosition SourcePosition
	Iteration    int
	Iterator     *ForIteratorEventData
}

type ForIteratorEventData struct {
	Name          string
	CanonicalName string
	Value         Value
}

type LoopBreakEventData struct {
	Loop         LoopKind
	LoopPosition SourcePosition
	Iteration    int
}

type LoopExitEventData struct {
	Loop                 LoopKind
	LoopPosition         SourcePosition
	Reason               LoopExitReason
	Iterations           int
	ConditionEvaluations int
}

type OperationEventData struct {
	Operator string
	Operands []Value
	Result   Value
}

type ShortCircuitEventData struct {
	Operator        string
	Left            Value
	Result          Value
	SkippedPosition SourcePosition
}

type ElementEventData struct {
	Name          string
	Indices       []int64
	Value         Value
	PreviousValue *Value
}
type ChoiceEventData struct {
	Selector Value
	Branch   string
}
type ArgumentEventData struct {
	Name          string
	CanonicalName string
	Value         Value
}
type FunctionEventData struct {
	Name      string
	Arguments []ArgumentEventData
	Result    *Value
	// Scope identifies the function's root scope. The call event itself
	// retains the caller's ScopePath, where the arguments were evaluated.
	Scope int
}

type OutputEventData struct {
	Value Value
	Text  string
}

type FailureEventData struct {
	Message    string
	Diagnostic *Diagnostic
	Operation  string
}
