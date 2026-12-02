package execution

import (
	"encoding/json"
	"errors"
	"strings"

	caminho "github.com/ppp16bit/descompila/caminho"
)

const (
	MaxOutputBytes = 64 << 10
	MaxEvents      = 2048
	MaxEventBytes  = 256 << 10
	MaxSteps       = 100_000
	MaxTextBytes   = 64 << 10
)

var (
	errOutputLimit = errors.New("limite de saída atingido")
	errEventLimit  = errors.New("limite de eventos atingido")
)

type EventMapper func(caminho.Event) (any, error)

type executionCollector struct {
	output     strings.Builder
	events     []any
	decisions  []DecisionObservation
	eventBytes int
	mapEvent   EventMapper
}

func newExecutionCollector(mapper EventMapper) *executionCollector {
	return &executionCollector{events: []any{}, mapEvent: mapper}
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
	if len(c.events) >= MaxEvents {
		return errEventLimit
	}
	mapped, err := c.mapEvent(event)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(mapped)
	if err != nil {
		return err
	}
	if len(encoded) > MaxEventBytes-c.eventBytes {
		return errEventLimit
	}
	c.events = append(c.events, mapped)
	if event.Category == caminho.EventDecisionCondition && event.Condition != nil {
		c.decisions = append(c.decisions, DecisionObservation{
			Line: event.Position.Line, Column: event.Position.Column, Result: event.Condition.Result,
		})
	}
	c.eventBytes += len(encoded)
	if len(c.events) == MaxEvents || c.eventBytes == MaxEventBytes {
		return errEventLimit
	}
	return nil
}
