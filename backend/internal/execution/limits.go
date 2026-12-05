package execution

import (
	"encoding/json"
	"errors"
	"strings"

	caminho "github.com/ppp16bit/descompila/caminho"
)

const (
	MaxOutputBytes      = 64 << 10
	MaxEvents           = 2048
	MaxEventBytes       = 256 << 10 // Encoded trace array.
	MaxSingleEventBytes = 16 << 10  // Encoded event, excluding array framing.
	maxDecisions        = 2048
	MaxSteps            = 100_000
	MaxTextBytes        = 64 << 10
)

var errOutputLimit = errors.New("limite de saída atingido")

// Legacy worker results may still carry this code.
var errEventLimit = errors.New("limite de eventos atingido")

type EventMapper func(caminho.Event) (any, error)

type executionCollector struct {
	output            strings.Builder
	events            []any
	decisions         []DecisionObservation
	eventBytes        int
	traceTruncated    bool
	decisionsOverflow bool
	mapEvent          EventMapper
}

func newExecutionCollector(mapper EventMapper) *executionCollector {
	return &executionCollector{events: []any{}, eventBytes: 2, mapEvent: mapper}
}

func (c *executionCollector) write(chunk string) error {
	if len(chunk) > MaxOutputBytes-c.output.Len() {
		return errOutputLimit
	}
	_, err := c.output.WriteString(chunk)
	if err != nil {
		return err
	}
	if c.output.Len() == MaxOutputBytes {
		return errOutputLimit
	}
	return nil
}

func (c *executionCollector) emit(event caminho.Event) error {
	c.observe(event)
	if c.traceTruncated {
		return nil
	}
	if len(c.events) >= MaxEvents || !boundedArguments(event.Function) {
		c.traceTruncated = true
		return nil
	}
	mapped, err := c.mapEvent(event)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(mapped)
	if err != nil {
		return err
	}
	bytes := len(encoded)
	if len(c.events) > 0 {
		bytes++
	}
	if len(encoded) > MaxSingleEventBytes || bytes > MaxEventBytes-c.eventBytes {
		c.traceTruncated = true
		return nil
	}
	c.events = append(c.events, mapped)
	c.eventBytes += bytes
	return nil
}

func (c *executionCollector) observe(event caminho.Event) {
	if c.decisionsOverflow || event.Category != caminho.EventDecisionCondition || event.Condition == nil {
		return
	}
	if len(c.decisions) == maxDecisions {
		// Incomplete observations cannot establish that a condition always had the same result.
		c.decisions = nil
		c.decisionsOverflow = true
		return
	}
	c.decisions = append(c.decisions, DecisionObservation{
		Line: event.Position.Line, Column: event.Position.Column, Result: event.Condition.Result,
	})
}

// A function call can repeat the same large text in many arguments. Bound
// the raw argument payload before the mapper and encoder expand those values.
func boundedArguments(function *caminho.FunctionEventData) bool {
	if function == nil {
		return true
	}
	size := len(function.Name)
	for _, arg := range function.Arguments {
		size += len(arg.Name) + len(arg.Value.Text)
		if size > MaxSingleEventBytes {
			return false
		}
	}
	return true
}
