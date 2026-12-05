package language

import (
	"fmt"
	"slices"
)

// Sparse storage keeps even a very large empty declaration inexpensive. A
// missing entry is distinguishable from zero, false and the empty string.
type runtimeCollection struct {
	dimensions []int64
	cells      map[[2]int64]Value
}
type collectionCell struct {
	variable *RuntimeVariable
	position [2]int64
}

func (c collectionCell) indices() []int64 { return c.position[:len(c.variable.Collection.dimensions)] }
func (c collectionCell) label() string {
	label := c.variable.Name
	for _, idx := range c.indices() {
		label += fmt.Sprintf("[%d]", idx)
	}
	return label
}

func (i *interpreter) declareCollection(d *VariableDeclaration) error {
	shape := make([]int64, len(d.Dimensions))
	if d.Type == nil || len(shape) > 2 {
		return runtimeError(d.Position, "Indique um tipo e uma ou duas dimensões para a coleção.")
	}
	for k, e := range d.Dimensions {
		v, err := i.evaluate(e)
		if err != nil {
			return err
		}
		n, ok := dimensionSize(v)
		if !ok {
			return runtimeError(e.NodePosition(), dimensionError(v))
		}
		shape[k] = n
	}
	if d.Elements != nil {
		if msg := checkShape(d.Name, shape, d.Elements); msg != "" {
			return runtimeError(d.Elements.Position, msg)
		}
	}
	v, err := i.environment.define(d.Name, d.CanonicalName, d.Type.Name, nil)
	if err != nil {
		return runtimeError(d.Position, err.Error())
	}
	v.Collection = &runtimeCollection{dimensions: shape, cells: make(map[[2]int64]Value)}
	if err := i.emitBinding(v, Event{
		Category: EventDeclaration,
		Position: d.Position,
		Declaration: &DeclarationEventData{
			Name:          d.Name,
			CanonicalName: d.CanonicalName,
			Type:          d.Type.Name,
			Dimensions:    slices.Clone(shape),
		},
	}); err != nil {
		return err
	}
	if d.Elements != nil {
		for r, row := range d.Elements.Rows {
			for c, e := range row {
				value, err := i.evaluate(e)
				if err != nil {
					return err
				}
				idx := [2]int64{int64(c), 0}
				if d.Elements.Matrix {
					idx = [2]int64{int64(r), int64(c)}
				}
				if _, err := i.storeCell(&collectionCell{v, idx}, value, e.NodePosition()); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (i *interpreter) resolveCell(name, key string, indices []Expression, pos SourcePosition) (*collectionCell, error) {
	v, ok := i.environment.resolve(name, key)
	if !ok || v.Collection == nil || len(indices) != len(v.Collection.dimensions) {
		return nil, runtimeError(pos, fmt.Sprintf("Confira os índices de %q.", name))
	}
	cell := &collectionCell{variable: v}
	for k, e := range indices {
		index, err := i.evaluate(e)
		if err != nil {
			return nil, err
		}
		extent := v.Collection.dimensions[k]
		if !validIndex(index, extent) {
			return nil, runtimeErrorWithHint(e.NodePosition(), indexError(name, displayLiteral(index), indexUpperBound(name, v.Collection.dimensions, k)), hintCollectionIndex)
		}
		cell.position[k] = int64(index.Number)
	}
	return cell, nil
}

func (i *interpreter) storeCell(c *collectionCell, value Value, pos SourcePosition) (*Value, error) {
	if value.Type != c.variable.Type {
		return nil, runtimeError(pos, fmt.Sprintf("A posição %s precisa de um valor do tipo %s.", c.label(), c.variable.Type))
	}
	cells := c.variable.Collection.cells
	var previous *Value
	if i.host.Emit != nil {
		if old, initialized := cells[c.position]; initialized {
			previous = &old
		}
	}
	cells[c.position] = value
	return previous, i.emitCell(EventElementWrite, c, value, previous, pos)
}

func (i *interpreter) readCell(e *IndexedExpression) (Value, error) {
	c, err := i.resolveCell(e.Name, e.CanonicalName, e.Indices, e.Position)
	if err != nil {
		return Value{}, err
	}
	v, ok := c.variable.Collection.cells[c.position]
	if !ok {
		return Value{}, runtimeErrorWithHint(e.Position, fmt.Sprintf("A posição %s ainda não recebeu um valor.", c.label()), hintEmptyCell)
	}
	return v, i.emitCell(EventElementRead, c, v, nil, e.Position)
}

func (i *interpreter) emitCell(category EventCategory, c *collectionCell, v Value, previous *Value, pos SourcePosition) error {
	event := Event{Category: category, Position: pos}
	if i.host.Emit != nil {
		event.Element = &ElementEventData{
			Name:          c.variable.Name,
			Indices:       slices.Clone(c.indices()),
			Value:         v,
			PreviousValue: valuePointer(previous),
		}
	}
	return i.emitBinding(c.variable, event)
}
