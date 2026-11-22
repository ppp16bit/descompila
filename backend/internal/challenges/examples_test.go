package challenges

import (
	"reflect"
	"strings"
	"testing"
)

func TestPublishedExamplesConfirmArithmeticAndSequence(t *testing.T) {
	for _, sample := range []struct {
		key        string
		inputs     []string
		output     string
		expression []string
		sequence   []string
	}{
		{"sum", []string{"2", "3"}, "5\n", []string{"2", "+", "3", "=", "5"}, nil},
		{"double", []string{"5"}, "10", []string{"5", "×", "2", "=", "10"}, nil},
		{"triple", []string{"8"}, "24\n", []string{"8", "×", "3", "=", "24"}, nil},
		{"maximum", []string{"4", "4"}, "4\n", []string{"4", "=", "4"}, nil},
		{"average", []string{"7", "8", "9"}, "8\n", []string{"(", "7", "+", "8", "+", "9", ")", "÷", "3", "=", "8"}, nil},
		{"parity", []string{"5"}, "ímpar\n", []string{"5", "=", "2", "×", "2", "+", "1"}, nil},
		{"prime", []string{"7"}, "primo\n", nil, []string{"1", "7"}},
		{"prime", []string{"9"}, "não primo\n", []string{"9", "=", "3", "×", "3"}, nil},
		{"prime", []string{"0"}, "não primo", []string{"0", "<", "2"}, nil},
		{"series_sum", []string{"1000000"}, "500000500000\n", []string{"1", "+", "…", "+", "1000000", "=", "500000500000"}, []string{"1", "2", "3", "4", "5", "6", "…", "1000000"}},
		{"even_sum", []string{"10"}, "30\n", []string{"2", "+", "…", "+", "10", "=", "30"}, []string{"2", "4", "6", "8", "10"}},
		{"factorial", []string{"5"}, "120\n", []string{"1", "×", "2", "×", "3", "×", "4", "×", "5", "=", "120"}, nil},
		{"factorial", []string{"0"}, "1\n", []string{"0!", "=", "1"}, nil},
		{"table", []string{"3"}, "3\n6\n9\n12\n15\n18\n21\n24\n27\n30\n", []string{"3", "×", "1", "=", "3"}, []string{"3", "6", "9", "12", "15", "18", "…", "30"}},
		{"countdown", []string{"3"}, "3\n2\n1\n0\n", nil, []string{"3", "2", "1", "0"}},
		{"fibonacci", []string{"6"}, "0\n1\n1\n2\n3\n5\n", nil, []string{"0", "1", "1", "2", "3", "5"}},
		{"swap", []string{"", "á 😀"}, "á 😀\n\n", nil, []string{"á 😀", ""}},
	} {
		t.Run(sample.key, func(t *testing.T) {
			example := TestCase{Inputs: sample.inputs, ExpectedOutput: sample.output}
			got := explainExample(sample.key, example)
			if !reflect.DeepEqual(got.Expression, sample.expression) || !reflect.DeepEqual(got.Sequence, sample.sequence) {
				t.Fatalf("explanation=%+v", got)
			}
			example.ExpectedOutput += "\n\n"
			if fallback := explainExample(sample.key, example); fallback.Title != "Observe a transformação" {
				t.Fatalf("mismatched example explained: %+v", fallback)
			}
		})
	}
}

func TestPublishedExamplesPreserveTextAndBoundCalculations(t *testing.T) {
	variables := explainExample("variables", TestCase{ExpectedOutput: " 10 \nAna 😀\nverdadeiro\n"})
	if !reflect.DeepEqual(variables.Sequence, []string{" 10 ", "Ana 😀", "verdadeiro"}) {
		t.Fatal(variables)
	}
	swap := explainExample("swap", TestCase{Inputs: []string{"  ", "outro\ntexto"}, ExpectedOutput: "outro\ntexto\n  \n"})
	if swap.Title != "Inverta a ordem" || swap.Sequence != nil {
		t.Fatal(swap)
	}
	empty := explainExample("hello", TestCase{})
	if !strings.Contains(empty.Description, "saída vazia") {
		t.Fatal(empty)
	}
	for _, key := range []string{"eligibility", "grade", "factorial", "fibonacci", "countdown", "series_sum", "even_sum", "table", "prime", "parity"} {
		for _, value := range []string{strings.Repeat("9", 100), "Infinity", "NaN", "1000001", "  ", "1e1000"} {
			got := explainExample(key, TestCase{Inputs: []string{value}, ExpectedOutput: "0\n"})
			if got.Title != "Observe a transformação" || got.Expression != nil || got.Sequence != nil {
				t.Fatalf("key=%s value=%q explanation=%+v", key, value, got)
			}
		}
	}
}
