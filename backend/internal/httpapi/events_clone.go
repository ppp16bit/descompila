package httpapi

import (
	"slices"

	"github.com/ppp16bit/descompila/backend/internal/execution"
)

var _ execution.EventCloner = eventDTO{}

func cloneValue(value valueDTO) (valueDTO, error) {
	cloned, err := execution.CloneEventValue(value.Value)
	if err != nil {
		return valueDTO{}, err
	}
	value.Value = cloned
	return value, nil
}

func cloneOptionalValue(value *valueDTO) (*valueDTO, error) {
	if value == nil {
		return nil, nil
	}
	cloned, err := cloneValue(*value)
	if err != nil {
		return nil, err
	}
	return &cloned, nil
}

// CloneExecutionEvent copies the HTTP projection without exporting its DTOs or
// coupling execution/rooms to HTTP. Keep this switch aligned with mapEvent.
func (event eventDTO) CloneExecutionEvent() (any, error) {
	event.ScopePath = slices.Clone(event.ScopePath)
	var err error
	switch data := event.Data.(type) {
	case nil, decisionConditionData, decisionBranchData,
		loopConditionData, loopBreakData, loopExitData, failureData:
		// Only strings, numbers, bools and enum values; the envelope is a value.
	case declarationData:
		data.Dimensions = slices.Clone(data.Dimensions)
		data.Value, err = cloneOptionalValue(data.Value)
		event.Data = data
	case assignmentData:
		data.PreviousValue, err = cloneOptionalValue(data.PreviousValue)
		if err == nil {
			data.Value, err = cloneValue(data.Value)
		}
		event.Data = data
	case readRequestData:
		data.Indices = slices.Clone(data.Indices)
		event.Data = data
	case readData:
		data.Indices = slices.Clone(data.Indices)
		data.Value, err = cloneValue(data.Value)
		event.Data = data
	case forRangeData:
		data.Start, err = cloneValue(data.Start)
		if err == nil {
			data.End, err = cloneValue(data.End)
		}
		if err == nil {
			data.Step, err = cloneValue(data.Step)
		}
		event.Data = data
	case loopIterationData:
		if data.Iterator != nil {
			iterator := *data.Iterator
			iterator.Value, err = cloneValue(iterator.Value)
			data.Iterator = &iterator
		}
		event.Data = data
	case operationData:
		if data.Operands != nil {
			operands := make([]valueDTO, len(data.Operands))
			for i, operand := range data.Operands {
				operands[i], err = cloneValue(operand)
				if err != nil {
					return nil, err
				}
			}
			data.Operands = operands
		}
		data.Result, err = cloneValue(data.Result)
		event.Data = data
	case shortCircuitData:
		data.Left, err = cloneValue(data.Left)
		if err == nil {
			data.Result, err = cloneValue(data.Result)
		}
		event.Data = data
	case elementData:
		data.Indices = slices.Clone(data.Indices)
		data.PreviousValue, err = cloneOptionalValue(data.PreviousValue)
		if err == nil {
			data.Value, err = cloneValue(data.Value)
		}
		event.Data = data
	case choiceData:
		data.Selector, err = cloneValue(data.Selector)
		event.Data = data
	case functionData:
		data.Arguments = slices.Clone(data.Arguments)
		for k, arg := range data.Arguments {
			data.Arguments[k].Value, err = cloneValue(arg.Value)
			if err != nil {
				return nil, err
			}
		}
		data.Result, err = cloneOptionalValue(data.Result)
		event.Data = data
	case outputData:
		data.Value, err = cloneValue(data.Value)
		event.Data = data
	default:
		// Generic extension data still has to be copyable. Future unknown
		// categories with no data continue to preserve their envelope.
		event.Data, err = execution.CloneEventValue(event.Data)
	}
	if err != nil {
		return nil, err
	}
	return event, nil
}
