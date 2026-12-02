package execution

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	caminho "github.com/ppp16bit/descompila/caminho"
)

// EventCloner keeps transport-specific event types in their owning package.
// Implementations must return independent data, preserve their concrete type,
// and perform only copying; they must not mutate the source or call services.
type EventCloner interface {
	CloneExecutionEvent() (any, error)
}

var errEventCopy = errors.New("não foi possível isolar os dados do evento")

// CloneResult isolates all owned mutable data. Err is deliberately retained:
// arbitrary errors cannot be cloned while preserving errors.Is/errors.As.
// Error objects must be treated as immutable by producers and consumers.
// On an unsupported event, the copy contains the safely copied event prefix.
func CloneResult(source *Result) (*Result, error) {
	if source == nil {
		return nil, nil
	}
	result := *source
	result.Decisions = slices.Clone(source.Decisions)
	result.Language.LexicalDiagnostics = slices.Clone(source.Language.LexicalDiagnostics)
	result.Language.SyntacticDiagnostics = slices.Clone(source.Language.SyntacticDiagnostics)
	result.Language.SemanticDiagnostics = slices.Clone(source.Language.SemanticDiagnostics)
	result.Language.RuntimeDiagnostics = slices.Clone(source.Language.RuntimeDiagnostics)
	for index := range result.Language.RuntimeDiagnostics {
		if hint := result.Language.RuntimeDiagnostics[index].Hint; hint != nil {
			copy := *hint
			result.Language.RuntimeDiagnostics[index].Hint = &copy
		}
	}
	if source.Events != nil {
		result.Events = make([]any, 0, len(source.Events))
	}
	for _, event := range source.Events {
		cloned, err := CloneEventValue(event)
		if err != nil {
			return &result, err
		}
		result.Events = append(result.Events, cloned)
	}
	return &result, nil
}

// CloneEventValue supports the concrete scalar/collection types used by event
// projections and generic producers. Other structs require an explicit cloner;
// unknown mutable values are never silently shared. No JSON conversion occurs.
func CloneEventValue(value any) (any, error) { return cloneEventValue(value, 0) }

func cloneEventValue(value any, depth int) (any, error) {
	// Application DTOs are shallow trees. Bound recursion for invalid cyclic or
	// excessively nested generic producer data instead of overflowing the stack.
	if depth > 64 {
		return nil, errEventCopy
	}
	switch v := value.(type) {
	case nil, bool, string, float64, float32, int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64, json.Number, caminho.EventCategory:
		return v, nil
	case EventCloner:
		return v.CloneExecutionEvent()
	case []any:
		if v == nil {
			return []any(nil), nil
		}
		result := make([]any, len(v))
		for i, item := range v {
			cloned, err := cloneEventValue(item, depth+1)
			if err != nil {
				return nil, err
			}
			result[i] = cloned
		}
		return result, nil
	case map[string]any:
		if v == nil {
			return map[string]any(nil), nil
		}
		result := make(map[string]any, len(v))
		for key, item := range v {
			cloned, err := cloneEventValue(item, depth+1)
			if err != nil {
				return nil, err
			}
			result[key] = cloned
		}
		return result, nil
	case []string:
		return slices.Clone(v), nil
	case []byte:
		return slices.Clone(v), nil
	case json.RawMessage:
		return slices.Clone(v), nil
	case map[string]string:
		if v == nil {
			return map[string]string(nil), nil
		}
		result := make(map[string]string, len(v))
		for key, item := range v {
			result[key] = item
		}
		return result, nil
	case struct{}:
		return v, nil
	default:
		return nil, fmt.Errorf("%w: %T", errEventCopy, value)
	}
}
