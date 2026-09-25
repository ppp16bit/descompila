package language

import (
	"fmt"
	"math"
	"strconv"
)

// Value is one immutable runtime value. Type determines which payload field is
// meaningful; Caminho never converts implicitly between primitive types.
type Value struct {
	Type    TypeName
	Number  float64
	Text    string
	Logical bool
}

func numberValue(value float64) Value {
	return Value{Type: TypeNumber, Number: value}
}

func textValue(value string) Value {
	return Value{Type: TypeText, Text: value}
}

func logicalValue(value bool) Value {
	return Value{Type: TypeLogical, Logical: value}
}

// FormatValue returns the spelling used by exiba and interpolation.
func FormatValue(value Value) (string, error) {
	switch value.Type {
	case TypeNumber:
		if !isFiniteNumber(value.Number) {
			return "", fmt.Errorf("o valor numérico não é finito")
		}
		if value.Number == 0 {
			return "0", nil
		}
		return strconv.FormatFloat(value.Number, 'f', -1, 64), nil
	case TypeText:
		return value.Text, nil
	case TypeLogical:
		if value.Logical {
			return "verdadeiro", nil
		}
		return "falso", nil
	default:
		return "", fmt.Errorf("tipo de valor de execução desconhecido: %q", value.Type)
	}
}

func isFiniteNumber(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func valuesEqual(left, right Value) (bool, bool) {
	if left.Type != right.Type {
		return false, false
	}
	switch left.Type {
	case TypeNumber:
		return left.Number == right.Number, true
	case TypeText:
		return left.Text == right.Text, true
	case TypeLogical:
		return left.Logical == right.Logical, true
	default:
		return false, false
	}
}
