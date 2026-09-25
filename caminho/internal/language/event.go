package language

// EventCategory identifies a structured execution event.
type EventCategory string

const (
	EventExecutionStarted  EventCategory = "execution_started"
	EventExecutionFinished EventCategory = "execution_finished"
	EventDeclaration       EventCategory = "declaration"
	EventAssignment        EventCategory = "assignment"
	EventUnaryOperation    EventCategory = "unary_operation"
	EventBinaryOperation   EventCategory = "binary_operation"
	EventShortCircuit      EventCategory = "short_circuit"
	EventOutput            EventCategory = "output"
	EventRuntimeError      EventCategory = "runtime_error"
	EventCancelled         EventCategory = "cancelled"
)

// Event carries exactly one category-specific payload. Values are copied into
// events so later assignments cannot change an already delivered explanation.
type Event struct {
	Category     EventCategory
	Position     SourcePosition
	Declaration  *DeclarationEventData
	Assignment   *AssignmentEventData
	Operation    *OperationEventData
	ShortCircuit *ShortCircuitEventData
	Output       *OutputEventData
	Failure      *FailureEventData
}

type DeclarationEventData struct {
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

type OutputEventData struct {
	Value Value
	Text  string
}

type FailureEventData struct {
	Message    string
	Diagnostic *Diagnostic
	Operation  string
}
