package challenges

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type ExampleExplanation struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Expression  []string `json:"expression,omitempty"`
	Sequence    []string `json:"sequence,omitempty"`
}

func explainExample(key string, example TestCase) ExampleExplanation {
	if explanation := explainPublishedCase(key, example); explanation != nil {
		return *explanation
	}
	if visualizationNumber(key) > 1 {
		inputs := quotedExampleValues(example.Inputs)
		lines := strings.Split(strings.TrimSuffix(example.ExpectedOutput, "\n"), "\n")
		return ExampleExplanation{
			Title: "Entrada e saída deste exemplo",
			Description: fmt.Sprintf("O programa recebe %s, nessa ordem. A saída esperada tem estas linhas: %s.",
				inputs, quotedExampleValues(lines)),
		}
	}
	description := "Considere as entradas na ordem indicada. Aplique a regra do enunciado e compare o resultado com a saída mostrada."
	switch len(example.Inputs) {
	case 0:
		description = "Este exemplo não fornece entradas. Use o enunciado para produzir exatamente a saída mostrada."
	case 1:
		description = "Use a entrada deste exemplo e a regra do enunciado para obter a saída mostrada. Compare também os espaços e as quebras de linha."
	}
	return ExampleExplanation{Title: "Observe a transformação", Description: description}
}

func quotedExampleValues(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = "«" + value + "»"
	}
	return strings.Join(quoted, ", ")
}

// The catalog key belongs to the challenge record. A calculation is only
// shown if it accounts for the published case in this snapshot.
func explainPublishedCase(key string, example TestCase) *ExampleExplanation {
	switch key {
	case "hello":
		if len(example.Inputs) != 0 {
			return nil
		}
		description := "Este exemplo não fornece entradas. Reproduza a mensagem da saída esperada, preservando a escrita, os espaços e as quebras de linha."
		if example.ExpectedOutput == "" {
			description = "Este exemplo não fornece entradas e espera uma saída vazia."
		}
		return &ExampleExplanation{Title: "Mostre a mensagem", Description: description}
	case "variables":
		if len(example.Inputs) != 0 {
			return nil
		}
		lines := strings.Split(strings.TrimSuffix(example.ExpectedOutput, "\n"), "\n")
		if len(lines) < 2 {
			return nil
		}
		explanation := &ExampleExplanation{Title: "Observe cada linha",
			Description: fmt.Sprintf("Este exemplo não fornece entradas. A saída apresenta %d linhas. Mantenha os valores e a ordem em que aparecem, sem alterar os espaços.", len(lines))}
		for _, line := range lines {
			if strings.TrimSpace(line) == "" {
				return explanation
			}
		}
		explanation.Sequence = shortSequence(lines)
		return explanation
	case "swap":
		if len(example.Inputs) != 2 {
			return nil
		}
		reversed := []string{example.Inputs[1], example.Inputs[0]}
		if matchesOutput(example, strings.Join(reversed, "\n")) {
			return &ExampleExplanation{Title: "Inverta a ordem", Description: "A segunda entrada aparece primeiro na saída. Depois aparece a primeira entrada.",
				Sequence: shortSequence(reversed)}
		}
		return nil
	}

	values := numericInputs(example.Inputs)
	switch {
	case key == "sum" && len(values) == 2:
		a, b := numberText(values[0]), numberText(values[1])
		return calculation(example, "Junte os dois valores", fmt.Sprintf("A soma de %s com %s é o valor que deve aparecer na saída.", a, b),
			[]string{a, "+", b}, numberText(values[0]+values[1]))
	case key == "maximum" && len(values) == 2:
		a, b := values[0], values[1]
		greater, smaller := numberText(max(a, b)), numberText(min(a, b))
		if !matchesOutput(example, greater) {
			return nil
		}
		operator := ">"
		description := fmt.Sprintf("%s é o maior dos dois valores e deve aparecer na saída.", greater)
		if a == b {
			operator, description = "=", "Os dois valores são iguais. A saída mantém esse valor."
		}
		return &ExampleExplanation{Title: "Compare os valores", Description: description, Expression: []string{greater, operator, smaller}}
	case key == "average" && len(values) == 3:
		return calculation(example, "Some e divida por três", "Primeiro some as três notas. Depois divida o total pela quantidade de notas.",
			[]string{"(", numberText(values[0]), "+", numberText(values[1]), "+", numberText(values[2]), ")", "÷", "3"},
			numberText((values[0]+values[1]+values[2])/3))
	case len(values) == 1:
		return explainSingleNumber(key, example, values[0])
	default:
		return nil
	}
}

func explainSingleNumber(key string, example TestCase, value float64) *ExampleExplanation {
	text := numberText(value)
	switch key {
	case "double", "triple":
		factor, title := 2, "Multiplique por dois"
		if key == "triple" {
			factor, title = 3, "Multiplique por três"
		}
		return calculation(example, title, fmt.Sprintf("Multiplique %s por %d e escreva o resultado.", text, factor),
			[]string{text, "×", strconv.Itoa(factor)}, numberText(value*float64(factor)))
	case "table":
		var rows []string
		for multiplier := 1; multiplier <= 10; multiplier++ {
			rows = append(rows, numberText(value*float64(multiplier)))
		}
		if matchesOutput(example, strings.Join(rows, "\n")) {
			return &ExampleExplanation{Title: "Repita de um a dez",
				Description: fmt.Sprintf("Multiplique %s por cada número de 1 a 10. Cada resultado ocupa uma linha da saída.", text),
				Expression:  []string{text, "×", "1", "=", rows[0]}, Sequence: shortSequence(rows)}
		}
	}
	n := int(value)
	if n < 0 || float64(n) != value {
		return nil
	}
	switch key {
	case "parity":
		word, description := "par", fmt.Sprintf("%d pode ser dividido em pares sem sobrar nenhuma unidade. Por isso, é par.", n)
		if n%2 != 0 {
			word, description = "ímpar", fmt.Sprintf("Ao formar pares com %d, sobra uma unidade. Por isso, é ímpar.", n)
		}
		if matchesOutput(example, word) {
			return &ExampleExplanation{Title: "Observe o que sobra", Description: description,
				Expression: []string{text, "=", "2", "×", strconv.Itoa(n / 2), "+", strconv.Itoa(n % 2)}}
		}
	case "prime":
		return explainDivisors(example, n)
	case "series_sum":
		if n >= 1 {
			return explainSum(example, "Some de um até o valor recebido",
				fmt.Sprintf("Inclua todos os números de 1 até %d, inclusive o último, na soma.", n), 1, 1, n, int64(n)*int64(n+1)/2)
		}
	case "even_sum":
		if n >= 1 {
			count := n / 2
			description := fmt.Sprintf("De 1 até %d, inclua somente os números divisíveis por dois.", n)
			if count == 0 {
				description = fmt.Sprintf("De 1 até %d, não há números pares para somar. A soma é zero.", n)
			}
			return explainSum(example, "Some somente os pares", description, 2, 2, count, int64(count)*int64(count+1))
		}
	case "factorial":
		if n <= 18 {
			return explainFactorial(example, n)
		}
	case "countdown":
		if n <= 100 {
			rows := make([]string, n+1)
			for i := range rows {
				rows[i] = strconv.Itoa(n - i)
			}
			if matchesOutput(example, strings.Join(rows, "\n")) {
				return &ExampleExplanation{Title: "Diminua uma unidade por vez",
					Description: fmt.Sprintf("Comece em %d e diminua de um em um até chegar a zero. O zero também aparece na saída.", n),
					Sequence:    shortSequence(rows)}
			}
		}
	case "fibonacci":
		if n >= 1 && n <= 30 {
			rows := make([]string, n)
			a, b := 0, 1
			for i := range rows {
				rows[i] = strconv.Itoa(a)
				a, b = b, a+b
			}
			if matchesOutput(example, strings.Join(rows, "\n")) {
				terms := "termos"
				if n == 1 {
					terms = "termo"
				}
				return &ExampleExplanation{Title: "Some os dois anteriores",
					Description: fmt.Sprintf("Neste exemplo, a sequência começa com 0 e 1. Cada termo seguinte soma os dois anteriores, até completar %d %s.", n, terms),
					Sequence:    shortSequence(rows)}
			}
		}
	}
	return nil
}

func explainDivisors(example TestCase, n int) *ExampleExplanation {
	divisor := 0
	for candidate := 2; candidate*candidate <= n; candidate++ {
		if n%candidate == 0 {
			divisor = candidate
			break
		}
	}
	word := "não primo"
	if n >= 2 && divisor == 0 {
		word = "primo"
	}
	if !matchesOutput(example, word) {
		return nil
	}
	text := strconv.Itoa(n)
	switch {
	case n < 2:
		return &ExampleExplanation{Title: "Comece pelo valor mínimo",
			Description: fmt.Sprintf("%d é menor que 2. Um número primo precisa ser maior que 1 e ter exatamente dois divisores positivos.", n),
			Expression:  []string{text, "<", "2"}}
	case divisor == 0:
		return &ExampleExplanation{Title: "Encontre os divisores",
			Description: fmt.Sprintf("Os únicos divisores positivos de %d são 1 e %d. Por isso, é primo.", n, n),
			Sequence:    []string{"1", text}}
	default:
		return &ExampleExplanation{Title: "Veja um divisor além de um",
			Description: fmt.Sprintf("%d também é divisível por %d, além de 1 e dele mesmo. Por isso, não é primo.", n, divisor),
			Expression:  []string{text, "=", strconv.Itoa(divisor), "×", strconv.Itoa(n / divisor)}}
	}
}

func explainSum(example TestCase, title, description string, first, step, count int, total int64) *ExampleExplanation {
	result := strconv.FormatInt(total, 10)
	if !matchesOutput(example, result) {
		return nil
	}
	last := strconv.Itoa(first + step*(count-1))
	expression := []string{strconv.Itoa(first)}
	switch count {
	case 0:
		expression = []string{"0"}
	case 1:
	case 2:
		expression = append(expression, "+", last)
	default:
		expression = append(expression, "+", "…", "+", last)
	}
	length := count
	if count > 8 {
		length = 6
	}
	sequence := make([]string, 0, min(count, 8))
	for i := 0; i < length; i++ {
		sequence = append(sequence, strconv.Itoa(first+step*i))
	}
	if count > 8 {
		sequence = append(sequence, "…", last)
	}
	return &ExampleExplanation{Title: title, Description: description, Expression: append(expression, "=", result), Sequence: sequence}
}

func explainFactorial(example TestCase, n int) *ExampleExplanation {
	product := int64(1)
	for i := 2; i <= n; i++ {
		product *= int64(i)
	}
	description := fmt.Sprintf("Multiplique os números de 1 até %d. O produto é o fatorial de %d.", n, n)
	factors := []string{"1"}
	switch {
	case n == 0:
		description = "O fatorial de zero é definido como 1."
		factors = []string{"0!"}
	case n == 1:
		factors = []string{"1!"}
	case n <= 5:
		for i := 2; i <= n; i++ {
			factors = append(factors, "×", strconv.Itoa(i))
		}
	default:
		factors = append(factors, "×", "2", "×", "…", "×", strconv.Itoa(n))
	}
	return calculation(example, "Multiplique os fatores", description, factors, strconv.FormatInt(product, 10))
}

func calculation(example TestCase, title, description string, expression []string, result string) *ExampleExplanation {
	if !matchesOutput(example, result) {
		return nil
	}
	return &ExampleExplanation{Title: title, Description: description, Expression: append(expression, "=", result)}
}

func matchesOutput(example TestCase, output string) bool {
	return example.ExpectedOutput == output || example.ExpectedOutput == output+"\n"
}

var decimalInput = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)$`)

func numericInputs(inputs []string) []float64 {
	if len(inputs) > 3 {
		return nil
	}
	out := make([]float64, 0, len(inputs))
	for _, input := range inputs {
		if len(input) > 24 || !decimalInput.MatchString(input) {
			return nil
		}
		number, err := strconv.ParseFloat(input, 64)
		if err != nil || math.Abs(number) > 1_000_000 {
			return nil
		}
		out = append(out, number)
	}
	return out
}

func numberText(value float64) string {
	if value == 0 {
		return "0"
	}
	if math.Abs(value) < 1e-6 {
		text := strconv.FormatFloat(value, 'e', -1, 64)
		return strings.Replace(text, "e-0", "e-", 1)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func shortSequence(values []string) []string {
	for _, value := range values {
		if utf8.RuneCountInString(value) > 32 || strings.ContainsAny(value, "\r\n") {
			return nil
		}
	}
	if len(values) <= 8 {
		return values
	}
	return append(append([]string{}, values[:6]...), "…", values[len(values)-1])
}
