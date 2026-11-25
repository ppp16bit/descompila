package main

import (
	"fmt"
	"strings"

	"github.com/ppp16bit/descompila/caminho/internal/language"
)

func explainEvent(event language.Event) (string, error) {
	prefix := explainPosition(event.Position)
	switch event.Category {
	case language.EventExecutionStarted:
		return prefix + "Execução iniciada.", nil
	case language.EventExecutionFinished:
		return prefix + "Execução concluída.", nil
	case language.EventDeclaration:
		if event.Declaration == nil {
			return "", nil
		}
		if !event.Declaration.Initialized || event.Declaration.Value == nil {
			return fmt.Sprintf("%sA variável %q foi declarada como %s, sem valor.", prefix, event.Declaration.Name, event.Declaration.Type), nil
		}
		value, err := language.FormatValue(*event.Declaration.Value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%sA variável %q foi declarada como %s com valor %s.", prefix, event.Declaration.Name, event.Declaration.Type, quoteTextValue(*event.Declaration.Value, value)), nil
	case language.EventAssignment:
		if event.Assignment == nil {
			return "", nil
		}
		value, err := formatValue(event.Assignment.NewValue)
		if err != nil {
			return "", err
		}
		if event.Assignment.PreviousValue == nil {
			return fmt.Sprintf("%sA variável %q recebeu %s.", prefix, event.Assignment.Name, value), nil
		}
		previous, err := formatValue(*event.Assignment.PreviousValue)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%sA variável %q mudou de %s para %s.", prefix, event.Assignment.Name, previous, value), nil
	case language.EventUnaryOperation, language.EventBinaryOperation:
		if event.Operation == nil {
			return "", nil
		}
		operands := make([]string, 0, len(event.Operation.Operands))
		for _, operand := range event.Operation.Operands {
			value, err := formatValue(operand)
			if err != nil {
				return "", err
			}
			operands = append(operands, value)
		}
		result, err := formatValue(event.Operation.Result)
		if err != nil {
			return "", err
		}
		expression := strings.Join(operands, " "+event.Operation.Operator+" ")
		if len(operands) == 1 {
			expression = event.Operation.Operator + " " + operands[0]
		}
		return fmt.Sprintf("%sOperação: %s → %s.", prefix, expression, result), nil
	case language.EventShortCircuit:
		if event.ShortCircuit == nil {
			return "", nil
		}
		result, err := formatValue(event.ShortCircuit.Result)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%sCurto-circuito de %q: resultado %s; a expressão em %s não foi avaliada.", prefix, event.ShortCircuit.Operator, result, sourcePosition(event.ShortCircuit.SkippedPosition)), nil
	case language.EventReadRequested:
		if event.ReadRequest == nil {
			return "", nil
		}
		return fmt.Sprintf("%sAguardando um valor %s para %q.", prefix, event.ReadRequest.Type, event.ReadRequest.Name), nil
	case language.EventReadCompleted:
		if event.Read == nil {
			return "", nil
		}
		value, err := formatValue(event.Read.Value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s%q recebeu %s.", prefix, event.Read.Name, value), nil
	case language.EventDecisionCondition:
		if event.Condition == nil {
			return "", nil
		}
		return fmt.Sprintf("%sA condição de %s resultou em %s.", prefix, event.Condition.Branch, logicalWord(event.Condition.Result)), nil
	case language.EventDecisionBranch:
		if event.Decision == nil {
			return "", nil
		}
		if event.Decision.Branch == language.DecisionBranchNone {
			return prefix + "Nenhum ramo da decisão foi selecionado.", nil
		}
		if event.Decision.Branch == language.DecisionBranchElseIf {
			return fmt.Sprintf("%sO ramo senao se %d foi selecionado.", prefix, event.Decision.ElseIfIndex), nil
		}
		return fmt.Sprintf("%sO ramo %s foi selecionado.", prefix, event.Decision.Branch), nil
	case language.EventForRange:
		if event.ForRange == nil {
			return "", nil
		}
		start, err := formatValue(event.ForRange.Start)
		if err != nil {
			return "", err
		}
		end, err := formatValue(event.ForRange.End)
		if err != nil {
			return "", err
		}
		step, err := formatValue(event.ForRange.Step)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%sO laço para usará %q de %s até %s, direção %s e passo %s.", prefix, event.ForRange.IteratorName, start, end, event.ForRange.Direction, step), nil
	case language.EventLoopIteration:
		if event.LoopIteration == nil {
			return "", nil
		}
		if event.LoopIteration.Iterator != nil {
			value, err := formatValue(event.LoopIteration.Iterator.Value)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%sIteração %d de %s iniciada com %q = %s.", prefix, event.LoopIteration.Iteration, event.LoopIteration.Loop, event.LoopIteration.Iterator.Name, value), nil
		}
		return fmt.Sprintf("%sIteração %d de %s iniciada.", prefix, event.LoopIteration.Iteration, event.LoopIteration.Loop), nil
	case language.EventLoopCondition:
		if event.LoopCondition == nil {
			return "", nil
		}
		return fmt.Sprintf("%sA condição %d de %s resultou em %s.", prefix, event.LoopCondition.ConditionEvaluation, event.LoopCondition.Loop, logicalWord(event.LoopCondition.Result)), nil
	case language.EventLoopBreak:
		if event.LoopBreak == nil {
			return "", nil
		}
		return fmt.Sprintf("%spare interrompeu a iteração %d de %s.", prefix, event.LoopBreak.Iteration, event.LoopBreak.Loop), nil
	case language.EventLoopExit:
		if event.LoopExit == nil {
			return "", nil
		}
		return fmt.Sprintf("%sO laço %s terminou por %s após %d iteração(ões).", prefix, event.LoopExit.Loop, loopExitReason(event.LoopExit.Reason), event.LoopExit.Iterations), nil
	case language.EventOutput:
		return prefix + "Saída do programa concluída.", nil
	case language.EventRuntimeError, language.EventCancelled:
		// The result presenter owns the complete terminal diagnostic so it appears
		// once even when the interpreter emitted a terminal event.
		return "", nil
	default:
		return "", nil
	}
}

func explainPosition(position language.SourcePosition) string {
	if position.Line < 1 {
		return ""
	}
	if position.Column < 1 {
		return fmt.Sprintf("[linha %d] ", position.Line)
	}
	return fmt.Sprintf("[linha %d, coluna %d] ", position.Line, position.Column)
}

func sourcePosition(position language.SourcePosition) string {
	if position.Line < 1 {
		return "uma posição desconhecida"
	}
	if position.Column < 1 {
		return fmt.Sprintf("linha %d", position.Line)
	}
	return fmt.Sprintf("linha %d, coluna %d", position.Line, position.Column)
}

func formatValue(value language.Value) (string, error) {
	formatted, err := language.FormatValue(value)
	if err != nil {
		return "", err
	}
	return quoteTextValue(value, formatted), nil
}

func quoteTextValue(value language.Value, formatted string) string {
	if value.Type == language.TypeText {
		return fmt.Sprintf("%q", formatted)
	}
	return formatted
}

func logicalWord(value bool) string {
	if value {
		return "verdadeiro"
	}
	return "falso"
}

func loopExitReason(reason language.LoopExitReason) string {
	switch reason {
	case language.LoopExitConditionFalse:
		return "condição falsa"
	case language.LoopExitBreak:
		return "pare"
	case language.LoopExitRangeComplete:
		return "intervalo concluído"
	default:
		return string(reason)
	}
}
