package language

import (
	"fmt"
	"math"
	"strconv"
)

// Literal values are safe to inspect without executing student expressions.
func literalValue(e Expression) (Value, bool) {
	switch n := e.(type) {
	case *NumberLiteral:
		v, err := strconv.ParseFloat(n.Raw, 64)
		return numberValue(v), err == nil && isFiniteNumber(v)
	case *BooleanLiteral:
		return logicalValue(n.Value), true
	case *StringLiteral:
		for _, part := range n.Parts {
			if _, ok := part.(*StringTextPart); !ok {
				return Value{}, false
			}
		}
		return textValue(n.Value), true
	case *GroupingExpression:
		return literalValue(n.Expression)
	case *UnaryExpression:
		v, ok := literalValue(n.Operand)
		if ok && v.Type == TypeNumber {
			switch n.Operator.Type {
			case TokenMinus:
				return numberValue(-v.Number), true
			case TokenPlus:
				return v, true
			}
		}
	}
	return Value{}, false
}

func alwaysTrue(e Expression) bool {
	v, ok := literalValue(e)
	return ok && v.Type == TypeLogical && v.Logical
}

// Above this limit consecutive integer positions cannot be distinguished by numero.
const maxDimension = 1<<53 - 1

func dimensionSize(v Value) (int64, bool) {
	if v.Type != TypeNumber || v.Number < 1 || v.Number > maxDimension || math.Trunc(v.Number) != v.Number {
		return 0, false
	}
	return int64(v.Number), true
}

func dimensionError(v Value) string {
	if v.Type == TypeNumber && v.Number > maxDimension {
		return fmt.Sprintf("A dimensão %s passou do maior tamanho permitido, %d.", displayLiteral(v), maxDimension)
	}
	return fmt.Sprintf("A dimensão %s é inválida. Use um inteiro positivo, como 1, 2 ou 3.", displayLiteral(v))
}

func displayLiteral(v Value) string {
	if v.Type == TypeText {
		return strconv.Quote(v.Text)
	}
	s, _ := FormatValue(v)
	return s
}

func indexUpperBound(name string, shape []int64, axis int) string {
	if extent := shape[axis]; extent > 0 {
		return strconv.FormatInt(extent-1, 10)
	}
	measure := "tamanho"
	if len(shape) == 2 {
		if axis == 0 {
			measure = "linhas"
		} else {
			measure = "colunas"
		}
	}
	return measure + "(" + name + ") - 1"
}

func indexError(name, received, upper string) string {
	return fmt.Sprintf("O índice %s de %q é inválido. Use um número inteiro de 0 a %s.", received, name, upper)
}

func validIndex(v Value, extent int64) bool {
	return v.Type == TypeNumber && v.Number >= 0 && math.Trunc(v.Number) == v.Number &&
		(extent == 0 || v.Number < float64(extent))
}

// Zero extents are unknown during static analysis. The same check runs with
// the actual extents before the interpreter evaluates any initializer element.
func checkShape(name string, shape []int64, init *CollectionInitializer) string {
	if (len(shape) == 2) != init.Matrix {
		return fmt.Sprintf("Organize os valores de %q de acordo com suas dimensões: um vetor tem uma lista e uma matriz tem uma lista por linha.", name)
	}
	if init.Matrix && shape[0] != 0 && int64(len(init.Rows)) != shape[0] {
		return fmt.Sprintf("A matriz %q precisa de %d linhas, mas recebeu %d.", name, shape[0], len(init.Rows))
	}
	width := shape[len(shape)-1]
	for row, values := range init.Rows {
		if width > 0 && int64(len(values)) != width {
			if init.Matrix {
				return fmt.Sprintf("A linha %d de %q precisa de %d valores, mas recebeu %d.", row, name, width, len(values))
			}
			return fmt.Sprintf("O vetor %q precisa de %d valores, mas recebeu %d.", name, width, len(values))
		}
	}
	return ""
}

func (a *semanticAnalyzer) analyzeCollection(d *VariableDeclaration, s *Symbol, state initializationState, reachable bool) initializationState {
	s.Dimensions = make([]int64, len(d.Dimensions))
	if len(s.Dimensions) < 1 || len(s.Dimensions) > 2 {
		a.addDiagnostic("Declare uma dimensão para um vetor ou duas para uma matriz.", d.Position)
		s.Invalid = true
		return state
	}
	if d.Type == nil {
		a.addDiagnostic("Indique o tipo dos elementos após as dimensões da coleção.", d.Position)
		s.Invalid = true
	}
	for k, e := range d.Dimensions {
		a.analyzeExpectedType(e, TypeNumber, "A dimensão", state, reachable)
		if v, ok := literalValue(e); ok && v.Type == TypeNumber {
			if n, ok := dimensionSize(v); ok {
				s.Dimensions[k] = n
			} else {
				a.addDiagnostic(dimensionError(v), e.NodePosition())
				s.Invalid = true
			}
		}
	}
	if d.Initializer != nil {
		a.addDiagnostic("Coloque os valores iniciais da coleção entre chaves.", d.Initializer.NodePosition())
		s.Invalid = true
	}
	if init := d.Elements; init != nil {
		if msg := checkShape(d.Name, s.Dimensions, init); msg != "" {
			a.addDiagnostic(msg, init.Position)
			s.Invalid = true
		}
		for _, row := range init.Rows {
			for _, e := range row {
				if d.Type != nil {
					a.analyzeExpectedType(e, s.Type, "Cada elemento", state, reachable)
				} else {
					a.analyzeExpression(e, state, reachable)
				}
			}
		}
	}
	// The shape exists at declaration. Initialization of individual cells is
	// checked at the actual index during execution, including computed indices.
	return state.with(s, true)
}

func (a *semanticAnalyzer) analyzeIndexed(name, key string, pos SourcePosition, indices []Expression, state initializationState, reachable bool) (TypeName, bool) {
	s, declared := a.symbols.resolve(name, key)
	valid := declared
	for k, e := range indices {
		kind, ok := a.analyzeExpression(e, state, reachable)
		valid = valid && ok
		if !declared || k >= len(s.Dimensions) {
			continue
		}
		var received string
		if v, known := literalValue(e); known && !validIndex(v, s.Dimensions[k]) {
			received = displayLiteral(v)
		} else if kind != unknownType && kind != TypeNumber {
			received = "do tipo " + string(kind)
			if id, ok := e.(*IdentifierExpression); ok {
				received = fmt.Sprintf("%q (%s)", id.Name, kind)
			}
		}
		if received != "" {
			issue := a.addDiagnostic(indexError(name, received, indexUpperBound(name, s.Dimensions, k)), e.NodePosition())
			a.hints.record(issue, hintCollectionIndex)
			valid = false
		}
	}
	if !declared {
		a.addUndeclaredVariable(name, pos)
		return unknownType, false
	}
	if len(s.Dimensions) == 0 {
		a.addDiagnostic(fmt.Sprintf("%q não é um vetor nem uma matriz.", name), pos)
		return unknownType, false
	}
	if len(indices) != len(s.Dimensions) {
		message := fmt.Sprintf("Use um índice para indicar a posição no vetor %q.", name)
		if len(s.Dimensions) == 2 {
			message = fmt.Sprintf("A matriz %q precisa de dois índices. Indique a linha e depois a coluna.", name)
		}
		a.addDiagnostic(message, pos)
		return unknownType, false
	}
	if reachable && !state.isInitialized(s) && !s.Invalid {
		a.addDiagnostic(fmt.Sprintf("A coleção %q ainda está sendo declarada.", name), pos)
		valid = false
	}
	return s.Type, valid && !s.Invalid
}
