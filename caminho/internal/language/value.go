package language

import (
	"fmt"
	"math"
	"strconv"
	"strings"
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

// FormatValue returns the spelling used by escreva and interpolation.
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

func convertInputValue(input string, typeName TypeName) (Value, error) {
	switch typeName {
	case TypeNumber:
		text := strings.TrimSpace(input)
		if !isInputNumber(text) {
			return Value{}, fmt.Errorf("era esperado um número como 12, -12 ou 12.5")
		}
		number, err := strconv.ParseFloat(text, 64)
		if err != nil || !isFiniteNumber(number) {
			return Value{}, fmt.Errorf("o número está fora do intervalo finito suportado")
		}
		return numberValue(number), nil
	case TypeText:
		return textValue(input), nil
	case TypeLogical:
		switch strings.TrimSpace(input) {
		case "verdadeiro":
			return logicalValue(true), nil
		case "falso":
			return logicalValue(false), nil
		default:
			return Value{}, fmt.Errorf("era esperado 'verdadeiro' ou 'falso'")
		}
	default:
		return Value{}, fmt.Errorf("o tipo %q não pode receber entrada", typeName)
	}
}

func isInputNumber(text string) bool {
	if text == "" {
		return false
	}
	current := 0
	if text[current] == '+' || text[current] == '-' {
		current++
		if current == len(text) {
			return false
		}
	}

	digitsBeforePoint := 0
	for current < len(text) && text[current] >= '0' && text[current] <= '9' {
		current++
		digitsBeforePoint++
	}
	if digitsBeforePoint == 0 {
		return false
	}
	if current == len(text) {
		return true
	}
	if text[current] != '.' {
		return false
	}
	current++
	digitsAfterPoint := 0
	for current < len(text) && text[current] >= '0' && text[current] <= '9' {
		current++
		digitsAfterPoint++
	}
	return digitsAfterPoint > 0 && current == len(text)
}
