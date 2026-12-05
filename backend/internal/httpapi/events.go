package httpapi

import caminho "github.com/ppp16bit/descompila/caminho"

// eventDTO is the stable HTTP envelope. Data contains only the fields selected
// below; interpreter event structs are never serialized directly.
type eventDTO struct {
	Category      caminho.EventCategory `json:"category"`
	Position      positionDTO           `json:"position"`
	Data          any                   `json:"data,omitempty"`
	ScopePath     []int                 `json:"scopePath,omitempty"`
	BindingScope  int                   `json:"bindingScope,omitempty"`
	CanonicalName string                `json:"canonicalName,omitempty"`
}

type valueDTO struct {
	Type  caminho.TypeName `json:"type"`
	Value any              `json:"value"`
}

type declarationData struct {
	Dimensions  []int64   `json:"dimensions,omitempty"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Initialized bool      `json:"initialized"`
	Value       *valueDTO `json:"value,omitempty"`
}

type assignmentData struct {
	Name          string    `json:"name"`
	PreviousValue *valueDTO `json:"previousValue,omitempty"`
	Value         valueDTO  `json:"value"`
}

type readRequestData struct {
	Indices []int64 `json:"indices,omitempty"`
	Name    string  `json:"name"`
	Type    string  `json:"type"`
}

type readData struct {
	Indices []int64  `json:"indices,omitempty"`
	Name    string   `json:"name"`
	Value   valueDTO `json:"value"`
}

type decisionConditionData struct {
	Branch      caminho.DecisionBranch `json:"branch"`
	ElseIfIndex int                    `json:"elseIfIndex,omitempty"`
	Result      bool                   `json:"result"`
}

type decisionBranchData struct {
	Branch      caminho.DecisionBranch `json:"branch"`
	ElseIfIndex int                    `json:"elseIfIndex,omitempty"`
}

type forRangeData struct {
	LoopLine  int                  `json:"loopLine,omitempty"`
	Iterator  string               `json:"iterator"`
	Start     valueDTO             `json:"start"`
	End       valueDTO             `json:"end"`
	Step      valueDTO             `json:"step"`
	Direction caminho.ForDirection `json:"direction"`
}

type loopConditionData struct {
	LoopLine   int              `json:"loopLine,omitempty"`
	Loop       caminho.LoopKind `json:"loop"`
	Evaluation int              `json:"evaluation"`
	Result     bool             `json:"result"`
}

type iteratorData struct {
	Name  string   `json:"name"`
	Value valueDTO `json:"value"`
}

type loopIterationData struct {
	LoopLine  int              `json:"loopLine,omitempty"`
	Loop      caminho.LoopKind `json:"loop"`
	Iteration int              `json:"iteration"`
	Iterator  *iteratorData    `json:"iterator,omitempty"`
}

type loopBreakData struct {
	LoopLine  int              `json:"loopLine,omitempty"`
	Loop      caminho.LoopKind `json:"loop"`
	Iteration int              `json:"iteration"`
}

type loopExitData struct {
	LoopLine   int                    `json:"loopLine,omitempty"`
	Loop       caminho.LoopKind       `json:"loop"`
	Reason     caminho.LoopExitReason `json:"reason"`
	Iterations int                    `json:"iterations"`
}

type operationData struct {
	Operator string     `json:"operator"`
	Operands []valueDTO `json:"operands"`
	Result   valueDTO   `json:"result"`
}

type shortCircuitData struct {
	Operator string   `json:"operator"`
	Left     valueDTO `json:"left"`
	Result   valueDTO `json:"result"`
}

type elementData struct {
	PreviousValue *valueDTO `json:"previousValue,omitempty"`
	Name          string    `json:"name"`
	Indices       []int64   `json:"indices"`
	Value         valueDTO  `json:"value"`
}
type choiceData struct {
	Selector valueDTO `json:"selector"`
	Branch   string   `json:"branch"`
}
type argumentData struct {
	CanonicalName string   `json:"canonicalName,omitempty"`
	Name          string   `json:"name"`
	Value         valueDTO `json:"value"`
}
type functionData struct {
	Scope     int            `json:"scope,omitempty"`
	Name      string         `json:"name"`
	Arguments []argumentData `json:"arguments,omitempty"`
	Result    *valueDTO      `json:"result,omitempty"`
}

type outputData struct {
	Value valueDTO `json:"value"`
	Text  string   `json:"text"`
}

type failureData struct {
	Message string `json:"message"`
}

func mapValue(value caminho.Value) valueDTO {
	mapped := valueDTO{Type: value.Type}
	switch value.Type {
	case caminho.TypeNumber:
		mapped.Value = value.Number
	case caminho.TypeText:
		mapped.Value = value.Text
	case caminho.TypeLogical:
		mapped.Value = value.Logical
	}
	return mapped
}

func mapOptionalValue(value *caminho.Value) *valueDTO {
	if value == nil {
		return nil
	}
	mapped := mapValue(*value)
	return &mapped
}

func mapEvent(event caminho.Event) eventDTO {
	mapped := eventDTO{Category: event.Category, Position: positionDTO{Line: event.Position.Line, Column: event.Position.Column},
		ScopePath: event.ScopePath, BindingScope: event.BindingScope, CanonicalName: event.CanonicalName}
	switch event.Category {
	case caminho.EventDeclaration:
		if d := event.Declaration; d != nil {
			mapped.Data = declarationData{Dimensions: d.Dimensions, Name: d.Name, Type: string(d.Type), Initialized: d.Initialized, Value: mapOptionalValue(d.Value)}
		}
	case caminho.EventAssignment:
		if d := event.Assignment; d != nil {
			mapped.Data = assignmentData{Name: d.Name, PreviousValue: mapOptionalValue(d.PreviousValue), Value: mapValue(d.NewValue)}
		}
	case caminho.EventReadRequested:
		if d := event.ReadRequest; d != nil {
			mapped.Data = readRequestData{Name: d.Name, Indices: d.Indices, Type: string(d.Type)}
		}
	case caminho.EventReadCompleted:
		if d := event.Read; d != nil {
			mapped.Data = readData{Name: d.Name, Indices: d.Indices, Value: mapValue(d.Value)}
		}
	case caminho.EventDecisionCondition:
		if d := event.Condition; d != nil {
			mapped.Data = decisionConditionData{Branch: d.Branch, ElseIfIndex: d.ElseIfIndex, Result: d.Result}
		}
	case caminho.EventDecisionBranch:
		if d := event.Decision; d != nil {
			mapped.Data = decisionBranchData{Branch: d.Branch, ElseIfIndex: d.ElseIfIndex}
		}
	case caminho.EventForRange:
		if d := event.ForRange; d != nil {
			mapped.Data = forRangeData{LoopLine: d.LoopPosition.Line, Iterator: d.IteratorName, Start: mapValue(d.Start), End: mapValue(d.End), Step: mapValue(d.Step), Direction: d.Direction}
		}
	case caminho.EventLoopCondition:
		if d := event.LoopCondition; d != nil {
			mapped.Data = loopConditionData{LoopLine: d.LoopPosition.Line, Loop: d.Loop, Evaluation: d.ConditionEvaluation, Result: d.Result}
		}
	case caminho.EventLoopIteration:
		if d := event.LoopIteration; d != nil {
			data := loopIterationData{LoopLine: d.LoopPosition.Line, Loop: d.Loop, Iteration: d.Iteration}
			if d.Iterator != nil {
				data.Iterator = &iteratorData{Name: d.Iterator.Name, Value: mapValue(d.Iterator.Value)}
			}
			mapped.Data = data
		}
	case caminho.EventLoopBreak:
		if d := event.LoopBreak; d != nil {
			mapped.Data = loopBreakData{LoopLine: d.LoopPosition.Line, Loop: d.Loop, Iteration: d.Iteration}
		}
	case caminho.EventLoopExit:
		if d := event.LoopExit; d != nil {
			mapped.Data = loopExitData{LoopLine: d.LoopPosition.Line, Loop: d.Loop, Reason: d.Reason, Iterations: d.Iterations}
		}
	case caminho.EventUnaryOperation, caminho.EventBinaryOperation:
		if d := event.Operation; d != nil {
			operands := make([]valueDTO, 0, len(d.Operands))
			for _, operand := range d.Operands {
				operands = append(operands, mapValue(operand))
			}
			mapped.Data = operationData{Operator: d.Operator, Operands: operands, Result: mapValue(d.Result)}
		}
	case caminho.EventShortCircuit:
		if d := event.ShortCircuit; d != nil {
			mapped.Data = shortCircuitData{Operator: d.Operator, Left: mapValue(d.Left), Result: mapValue(d.Result)}
		}
	case caminho.EventElementRead, caminho.EventElementWrite:
		if d := event.Element; d != nil {
			mapped.Data = elementData{Name: d.Name, Indices: d.Indices, Value: mapValue(d.Value), PreviousValue: mapOptionalValue(d.PreviousValue)}
		}
	case caminho.EventChoice:
		if d := event.Choice; d != nil {
			mapped.Data = choiceData{Selector: mapValue(d.Selector), Branch: d.Branch}
		}
	case caminho.EventFunctionCall, caminho.EventFunctionReturn:
		if d := event.Function; d != nil {
			args := make([]argumentData, len(d.Arguments))
			for k, p := range d.Arguments {
				args[k] = argumentData{Name: p.Name, CanonicalName: p.CanonicalName, Value: mapValue(p.Value)}
			}
			mapped.Data = functionData{Name: d.Name, Scope: d.Scope, Arguments: args, Result: mapOptionalValue(d.Result)}
		}
	case caminho.EventOutput:
		if d := event.Output; d != nil {
			mapped.Data = outputData{Value: mapValue(d.Value), Text: d.Text}
		}
	case caminho.EventRuntimeError, caminho.EventCancelled:
		if d := event.Failure; d != nil {
			mapped.Data = failureData{Message: d.Message}
		}
	}
	return mapped
}
