package language

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// InputRequest reserves the host contract for the future leia implementation.
type InputRequest struct {
	Name          string
	CanonicalName string
	Type          TypeName
	Position      SourcePosition
}

// Host isolates the interpreter from terminals, networks, and user interfaces.
// Read is intentionally unused in this first execution stage.
type Host struct {
	Read  func(context.Context, InputRequest) (string, error)
	Write func(context.Context, string) error
	Emit  func(context.Context, Event) error
}

// ExecutionResult preserves diagnostics from every language stage. Err is
// reserved for cancellation and failures in the host integration.
type ExecutionResult struct {
	Program              *Program
	LexicalDiagnostics   []Diagnostic
	SyntacticDiagnostics []Diagnostic
	SemanticDiagnostics  []Diagnostic
	RuntimeDiagnostics   []Diagnostic
	Err                  error
	Cancelled            bool
	Started              bool
}

// Succeeded reports whether validation and execution completed successfully.
func (r ExecutionResult) Succeeded() bool {
	return r.Started &&
		!r.Cancelled &&
		r.Err == nil &&
		len(r.LexicalDiagnostics) == 0 &&
		len(r.SyntacticDiagnostics) == 0 &&
		len(r.SemanticDiagnostics) == 0 &&
		len(r.RuntimeDiagnostics) == 0
}

var ErrWriteCallbackMissing = errors.New("o host não forneceu a função Write necessária para produzir saída")

// HostError preserves the external cause and identifies which integration
// operation failed. It does not invent a source diagnostic for a host failure.
type HostError struct {
	Operation string
	Position  SourcePosition
	Err       error
}

func (e *HostError) Error() string {
	return fmt.Sprintf("falha ao %s: %v", e.Operation, e.Err)
}

func (e *HostError) Unwrap() error { return e.Err }

// Run performs the complete source pipeline. No execution callback is invoked
// unless lexical, syntactic, and semantic validation all succeed.
func Run(ctx context.Context, source string, host Host) ExecutionResult {
	tokens, lexicalDiagnostics := Lex(source)
	program, syntacticDiagnostics := Parse(tokens)
	result := ExecutionResult{
		Program:              program,
		LexicalDiagnostics:   lexicalDiagnostics,
		SyntacticDiagnostics: syntacticDiagnostics,
	}
	if len(lexicalDiagnostics) != 0 ||
		len(syntacticDiagnostics) != 0 ||
		program == nil ||
		!program.Valid {
		return result
	}

	result.SemanticDiagnostics = Analyze(program)
	if len(result.SemanticDiagnostics) != 0 {
		return result
	}

	execution := Execute(ctx, program, host)
	execution.LexicalDiagnostics = result.LexicalDiagnostics
	execution.SyntacticDiagnostics = result.SyntacticDiagnostics
	execution.SemanticDiagnostics = result.SemanticDiagnostics
	return execution
}

// Execute traverses an AST directly. Its precondition is stronger than
// Program.Valid: callers must already have preserved lexical diagnostics and
// obtained no diagnostics from Parse and Analyze. Run enforces this contract
// for source text. Execute never mutates the AST and creates a fresh environment.
func Execute(ctx context.Context, program *Program, host Host) ExecutionResult {
	result := ExecutionResult{Program: program}
	if program == nil {
		result.RuntimeDiagnostics = []Diagnostic{{
			Message: "A execução não foi iniciada porque a AST do programa não foi fornecida.",
			Line:    1,
			Column:  1,
		}}
		return result
	}
	if !program.Valid {
		result.RuntimeDiagnostics = []Diagnostic{{
			Message: "A execução não foi iniciada porque a AST possui erros sintáticos.",
			Line:    1,
			Column:  1,
		}}
		return result
	}
	if ctx == nil {
		ctx = context.Background()
	}

	runner := &interpreter{
		ctx:         ctx,
		host:        host,
		environment: NewEnvironment(nil),
	}
	if err := runner.checkContext(program.Position); err != nil {
		return runner.finishFailure(result, err)
	}
	if err := runner.emit(Event{
		Category: EventExecutionStarted,
		Position: program.Position,
	}); err != nil {
		return runner.finishFailure(result, err)
	}
	result.Started = true

	if err := runner.executeStatements(program.Statements); err != nil {
		return runner.finishFailure(result, err)
	}
	if err := runner.emit(Event{
		Category: EventExecutionFinished,
		Position: program.Position,
	}); err != nil {
		return runner.finishFailure(result, err)
	}
	if err := runner.checkContext(program.Position); err != nil {
		return runner.finishFailure(result, err)
	}
	return result
}

type interpreter struct {
	ctx         context.Context
	host        Host
	environment *Environment
}

type runtimeFailure struct {
	diagnostic Diagnostic
}

func (e *runtimeFailure) Error() string { return e.diagnostic.Message }

type cancellationFailure struct {
	cause                 error
	position              SourcePosition
	terminalEventPossible bool
}

func (e *cancellationFailure) Error() string { return e.cause.Error() }
func (e *cancellationFailure) Unwrap() error { return e.cause }

func (i *interpreter) executeStatements(statements []Statement) error {
	for _, statement := range statements {
		if err := i.executeStatement(statement); err != nil {
			return err
		}
	}
	return nil
}

func (i *interpreter) executeStatement(statement Statement) error {
	if statement == nil {
		return runtimeError(SourcePosition{Line: 1, Column: 1}, "A AST contém um comando ausente e não pode ser executada.")
	}
	if err := i.checkContext(statement.NodePosition()); err != nil {
		return err
	}

	switch node := statement.(type) {
	case *VariableDeclaration:
		return i.executeDeclaration(node)
	case *Assignment:
		return i.executeAssignment(node)
	case *ShowStatement:
		return i.executeShow(node)
	case *ReadStatement:
		return unsupportedStatement("leia", node.Position)
	case *IfStatement:
		return unsupportedStatement("se", node.Position)
	case *ForStatement:
		return unsupportedStatement("para", node.Position)
	case *WhileStatement:
		return unsupportedStatement("enquanto", node.Position)
	case *RepeatStatement:
		return unsupportedStatement("repita", node.Position)
	case *BreakStatement:
		return unsupportedStatement("pare", node.Position)
	default:
		return runtimeError(statement.NodePosition(), "Este comando ainda não pode ser executado pelo interpretador.")
	}
}

func (i *interpreter) executeDeclaration(declaration *VariableDeclaration) error {
	typeName := unknownType
	if declaration.Type != nil {
		typeName = declaration.Type.Name
	}

	var initialValue *Value
	if declaration.Initializer != nil {
		value, err := i.evaluate(declaration.Initializer)
		if err != nil {
			return err
		}
		if typeName == unknownType {
			typeName = value.Type
		}
		if typeName != value.Type {
			return runtimeError(
				declaration.Initializer.NodePosition(),
				fmt.Sprintf("A variável %q é do tipo %s, mas recebeu um valor do tipo %s durante a execução.", declaration.Name, typeName, value.Type),
			)
		}
		copy := value
		initialValue = &copy
	}
	if typeName == unknownType {
		return runtimeError(declaration.Position, fmt.Sprintf("A variável %q não possui um tipo de execução definido.", declaration.Name))
	}

	variable, err := i.environment.define(
		declaration.Name,
		declaration.CanonicalName,
		typeName,
		initialValue,
	)
	if err != nil {
		return runtimeError(declaration.Position, err.Error())
	}
	eventValue := valuePointer(initialValue)
	return i.emit(Event{
		Category: EventDeclaration,
		Position: declaration.Position,
		Declaration: &DeclarationEventData{
			Name:          variable.Name,
			CanonicalName: variable.CanonicalName,
			Type:          variable.Type,
			Initialized:   variable.Initialized,
			Value:         eventValue,
		},
	})
}

func (i *interpreter) executeAssignment(assignment *Assignment) error {
	variable, exists := i.environment.resolve(assignment.Name, assignment.CanonicalName)
	if !exists {
		return runtimeError(assignment.Position, fmt.Sprintf("A variável %q não existe no ambiente de execução.", assignment.Name))
	}
	value, err := i.evaluate(assignment.Value)
	if err != nil {
		return err
	}
	if variable.Type != value.Type {
		return runtimeError(
			assignment.Value.NodePosition(),
			fmt.Sprintf("A variável %q é do tipo %s, mas recebeu um valor do tipo %s durante a execução.", assignment.Name, variable.Type, value.Type),
		)
	}

	variable, previous, err := i.environment.assign(assignment.Name, assignment.CanonicalName, value)
	if err != nil {
		return runtimeError(assignment.Position, err.Error())
	}
	return i.emit(Event{
		Category: EventAssignment,
		Position: assignment.Position,
		Assignment: &AssignmentEventData{
			Name:          variable.Name,
			CanonicalName: variable.CanonicalName,
			PreviousValue: previous,
			NewValue:      value,
		},
	})
}

func (i *interpreter) executeShow(statement *ShowStatement) error {
	value, err := i.evaluate(statement.Expression)
	if err != nil {
		return err
	}
	formatted, err := FormatValue(value)
	if err != nil {
		return runtimeError(statement.Expression.NodePosition(), fmt.Sprintf("Não foi possível formatar o valor de 'exiba': %v.", err))
	}
	output := formatted + "\n"
	if err := i.write(output, statement.Position); err != nil {
		return err
	}
	return i.emit(Event{
		Category: EventOutput,
		Position: statement.Position,
		Output: &OutputEventData{
			Value: value,
			Text:  output,
		},
	})
}

func (i *interpreter) evaluate(expression Expression) (Value, error) {
	if expression == nil {
		return Value{}, runtimeError(SourcePosition{Line: 1, Column: 1}, "A AST contém uma expressão ausente e não pode ser executada.")
	}
	if err := i.checkContext(expression.NodePosition()); err != nil {
		return Value{}, err
	}

	switch node := expression.(type) {
	case *NumberLiteral:
		return i.evaluateNumber(node)
	case *StringLiteral:
		return i.evaluateString(node)
	case *BooleanLiteral:
		return logicalValue(node.Value), nil
	case *IdentifierExpression:
		return i.evaluateIdentifier(node.Name, node.CanonicalName, node.Position)
	case *GroupingExpression:
		return i.evaluate(node.Expression)
	case *UnaryExpression:
		return i.evaluateUnary(node)
	case *BinaryExpression:
		return i.evaluateBinary(node)
	default:
		return Value{}, runtimeError(expression.NodePosition(), "Esta expressão ainda não pode ser executada pelo interpretador.")
	}
}

func (i *interpreter) evaluateNumber(literal *NumberLiteral) (Value, error) {
	number, err := strconv.ParseFloat(literal.Raw, 64)
	if err != nil || !isFiniteNumber(number) {
		return Value{}, runtimeError(
			literal.Position,
			fmt.Sprintf("O número %q está fora do intervalo finito suportado durante a execução.", literal.Raw),
		)
	}
	return numberValue(number), nil
}

func (i *interpreter) evaluateString(literal *StringLiteral) (Value, error) {
	if len(literal.Parts) == 0 {
		return textValue(literal.Value), nil
	}

	var result strings.Builder
	for _, part := range literal.Parts {
		if part == nil {
			return Value{}, runtimeError(literal.Position, "O texto interpolado contém uma parte ausente na AST.")
		}
		if err := i.checkContext(part.NodePosition()); err != nil {
			return Value{}, err
		}
		switch node := part.(type) {
		case *StringTextPart:
			result.WriteString(node.Value)
		case *StringIdentifierPart:
			value, err := i.evaluateIdentifier(node.Name, node.CanonicalName, node.Position)
			if err != nil {
				return Value{}, err
			}
			formatted, err := FormatValue(value)
			if err != nil {
				return Value{}, runtimeError(node.Position, fmt.Sprintf("Não foi possível interpolar %q: %v.", node.Name, err))
			}
			result.WriteString(formatted)
		case *StringExpressionPart:
			if node.Expression == nil {
				return Value{}, runtimeError(node.Position, "A interpolação não possui uma expressão executável.")
			}
			value, err := i.evaluate(node.Expression)
			if err != nil {
				return Value{}, err
			}
			formatted, err := FormatValue(value)
			if err != nil {
				return Value{}, runtimeError(node.Position, fmt.Sprintf("Não foi possível formatar a interpolação: %v.", err))
			}
			result.WriteString(formatted)
		default:
			return Value{}, runtimeError(part.NodePosition(), "Esta parte da interpolação ainda não pode ser executada.")
		}
	}
	return textValue(result.String()), nil
}

func (i *interpreter) evaluateIdentifier(name, canonicalName string, position SourcePosition) (Value, error) {
	variable, exists := i.environment.resolve(name, canonicalName)
	if !exists {
		return Value{}, runtimeError(position, fmt.Sprintf("A variável %q não existe no ambiente de execução.", name))
	}
	if !variable.Initialized {
		return Value{}, runtimeError(position, fmt.Sprintf("A variável %q ainda não possui um valor durante a execução.", name))
	}
	return variable.Value, nil
}

func (i *interpreter) evaluateUnary(expression *UnaryExpression) (Value, error) {
	operand, err := i.evaluate(expression.Operand)
	if err != nil {
		return Value{}, err
	}
	position := positionOfOperator(expression.Operator, expression.Position)
	var result Value
	switch expression.Operator.Type {
	case TokenPlus:
		if operand.Type != TypeNumber {
			return Value{}, runtimeOperandTypeError(position, expression.Operator, TypeNumber, operand.Type)
		}
		result = numberValue(operand.Number)
	case TokenMinus:
		if operand.Type != TypeNumber {
			return Value{}, runtimeOperandTypeError(position, expression.Operator, TypeNumber, operand.Type)
		}
		result = numberValue(-operand.Number)
		if !isFiniteNumber(result.Number) {
			return Value{}, nonFiniteResultError(position, expression.Operator)
		}
	case TokenNao:
		if operand.Type != TypeLogical {
			return Value{}, runtimeOperandTypeError(position, expression.Operator, TypeLogical, operand.Type)
		}
		result = logicalValue(!operand.Logical)
	default:
		return Value{}, runtimeError(position, fmt.Sprintf("O operador %q não pode ser executado como unário.", operatorName(expression.Operator)))
	}

	if err := i.emit(Event{
		Category: EventUnaryOperation,
		Position: position,
		Operation: &OperationEventData{
			Operator: operatorName(expression.Operator),
			Operands: []Value{operand},
			Result:   result,
		},
	}); err != nil {
		return Value{}, err
	}
	return result, nil
}

func (i *interpreter) evaluateBinary(expression *BinaryExpression) (Value, error) {
	left, err := i.evaluate(expression.Left)
	if err != nil {
		return Value{}, err
	}
	position := positionOfOperator(expression.Operator, expression.Position)

	if expression.Operator.Type == TokenE || expression.Operator.Type == TokenOu {
		if left.Type != TypeLogical {
			return Value{}, runtimeOperandTypeError(position, expression.Operator, TypeLogical, left.Type)
		}
		shortCircuits := expression.Operator.Type == TokenE && !left.Logical ||
			expression.Operator.Type == TokenOu && left.Logical
		if shortCircuits {
			result := logicalValue(left.Logical)
			if err := i.emit(Event{
				Category: EventShortCircuit,
				Position: position,
				ShortCircuit: &ShortCircuitEventData{
					Operator:        operatorName(expression.Operator),
					Left:            left,
					Result:          result,
					SkippedPosition: expression.Right.NodePosition(),
				},
			}); err != nil {
				return Value{}, err
			}
			return result, nil
		}
	}

	right, err := i.evaluate(expression.Right)
	if err != nil {
		return Value{}, err
	}
	result, err := i.applyBinary(expression.Operator, left, right, position)
	if err != nil {
		return Value{}, err
	}
	if err := i.emit(Event{
		Category: EventBinaryOperation,
		Position: position,
		Operation: &OperationEventData{
			Operator: operatorName(expression.Operator),
			Operands: []Value{left, right},
			Result:   result,
		},
	}); err != nil {
		return Value{}, err
	}
	return result, nil
}

func (i *interpreter) applyBinary(operator Token, left, right Value, position SourcePosition) (Value, error) {
	switch operator.Type {
	case TokenPlus, TokenMinus, TokenStar, TokenSlash:
		if left.Type != TypeNumber || right.Type != TypeNumber {
			return Value{}, runtimeBinaryTypeError(position, operator, TypeNumber, left.Type, right.Type)
		}
		if operator.Type == TokenSlash && right.Number == 0 {
			return Value{}, runtimeError(position, "Não é possível dividir um número por zero.")
		}
		var number float64
		switch operator.Type {
		case TokenPlus:
			number = left.Number + right.Number
		case TokenMinus:
			number = left.Number - right.Number
		case TokenStar:
			number = left.Number * right.Number
		case TokenSlash:
			number = left.Number / right.Number
		}
		if !isFiniteNumber(number) {
			return Value{}, nonFiniteResultError(position, operator)
		}
		return numberValue(number), nil
	case TokenGreater, TokenLess, TokenGreaterEqual, TokenLessEqual:
		if left.Type != TypeNumber || right.Type != TypeNumber {
			return Value{}, runtimeBinaryTypeError(position, operator, TypeNumber, left.Type, right.Type)
		}
		switch operator.Type {
		case TokenGreater:
			return logicalValue(left.Number > right.Number), nil
		case TokenLess:
			return logicalValue(left.Number < right.Number), nil
		case TokenGreaterEqual:
			return logicalValue(left.Number >= right.Number), nil
		default:
			return logicalValue(left.Number <= right.Number), nil
		}
	case TokenEqualEqual, TokenNotEqual:
		equal, comparable := valuesEqual(left, right)
		if !comparable {
			return Value{}, runtimeError(
				position,
				fmt.Sprintf("O operador %q exige valores do mesmo tipo durante a execução.", operatorName(operator)),
			)
		}
		if operator.Type == TokenNotEqual {
			equal = !equal
		}
		return logicalValue(equal), nil
	case TokenE, TokenOu:
		if left.Type != TypeLogical || right.Type != TypeLogical {
			return Value{}, runtimeBinaryTypeError(position, operator, TypeLogical, left.Type, right.Type)
		}
		if operator.Type == TokenE {
			return logicalValue(left.Logical && right.Logical), nil
		}
		return logicalValue(left.Logical || right.Logical), nil
	default:
		return Value{}, runtimeError(position, fmt.Sprintf("O operador %q não pode ser executado como binário.", operatorName(operator)))
	}
}

func (i *interpreter) write(text string, position SourcePosition) error {
	if err := i.checkContext(position); err != nil {
		return err
	}
	if i.host.Write == nil {
		return &HostError{Operation: "produzir saída", Position: position, Err: ErrWriteCallbackMissing}
	}
	callbackError := i.host.Write(i.ctx, text)
	return callbackResult(i.ctx, callbackError, "produzir saída", position, true)
}

func (i *interpreter) emit(event Event) error {
	if err := i.checkContext(event.Position); err != nil {
		return err
	}
	if i.host.Emit == nil {
		return i.checkContext(event.Position)
	}
	callbackError := i.host.Emit(i.ctx, event)
	return callbackResult(
		i.ctx,
		callbackError,
		"emitir evento",
		event.Position,
		callbackError == nil,
	)
}

func (i *interpreter) checkContext(position SourcePosition) error {
	if err := i.ctx.Err(); err != nil {
		return &cancellationFailure{cause: err, position: position, terminalEventPossible: true}
	}
	return nil
}

func (i *interpreter) finishFailure(result ExecutionResult, failure error) ExecutionResult {
	var runtime *runtimeFailure
	if errors.As(failure, &runtime) {
		diagnostic := runtime.diagnostic
		result.RuntimeDiagnostics = append(result.RuntimeDiagnostics, diagnostic)
		event := Event{
			Category: EventRuntimeError,
			Position: SourcePosition{Line: diagnostic.Line, Column: diagnostic.Column},
			Failure: &FailureEventData{
				Message:    diagnostic.Message,
				Diagnostic: &diagnostic,
			},
		}
		return i.mergeTerminalFailure(result, i.emitTerminal(event))
	}

	var cancellation *cancellationFailure
	if errors.As(failure, &cancellation) {
		result.Cancelled = true
		result.Err = cancellation.cause
		var hostFailure *HostError
		errors.As(cancellation.cause, &hostFailure)
		event := Event{
			Category: EventCancelled,
			Position: cancellation.position,
			Failure: &FailureEventData{
				Message:   cancellation.cause.Error(),
				Operation: operationOf(hostFailure),
			},
		}
		if cancellation.terminalEventPossible {
			result = i.mergeTerminalFailure(result, i.emitTerminal(event))
		}
		return result
	}

	result.Err = failure
	var hostFailure *HostError
	if errors.As(failure, &hostFailure) && hostFailure.Operation != "emitir evento" {
		event := Event{
			Category: EventRuntimeError,
			Position: hostFailure.Position,
			Failure: &FailureEventData{
				Message:   hostFailure.Error(),
				Operation: hostFailure.Operation,
			},
		}
		result = i.mergeTerminalFailure(result, i.emitTerminal(event))
	}
	return result
}

func (i *interpreter) emitTerminal(event Event) error {
	if i.host.Emit == nil {
		return nil
	}
	contextBefore := i.ctx.Err()
	callbackError := i.host.Emit(i.ctx, event)
	if contextBefore != nil {
		if callbackError == nil {
			return nil
		}
		return &HostError{
			Operation: "emitir evento terminal",
			Position:  event.Position,
			Err:       callbackError,
		}
	}
	return callbackResult(i.ctx, callbackError, "emitir evento terminal", event.Position, false)
}

func callbackResult(
	ctx context.Context,
	callbackError error,
	operation string,
	position SourcePosition,
	terminalEventPossible bool,
) error {
	var hostFailure *HostError
	if callbackError != nil {
		hostFailure = &HostError{
			Operation: operation,
			Position:  position,
			Err:       callbackError,
		}
	}

	if ctxError := ctx.Err(); ctxError != nil {
		cause := error(ctxError)
		if hostFailure != nil {
			cause = errors.Join(ctxError, hostFailure)
		}
		return &cancellationFailure{
			cause:                 cause,
			position:              position,
			terminalEventPossible: terminalEventPossible,
		}
	}
	if errors.Is(callbackError, context.Canceled) || errors.Is(callbackError, context.DeadlineExceeded) {
		return &cancellationFailure{
			cause:                 hostFailure,
			position:              position,
			terminalEventPossible: terminalEventPossible,
		}
	}
	if hostFailure != nil {
		return hostFailure
	}
	return nil
}

func (i *interpreter) mergeTerminalFailure(result ExecutionResult, failure error) ExecutionResult {
	if failure == nil {
		return result
	}

	var cancellation *cancellationFailure
	if errors.As(failure, &cancellation) {
		result.Cancelled = true
		result.Err = joinErrors(result.Err, cancellation.cause)
		return result
	}
	result.Err = joinErrors(result.Err, failure)
	return result
}

func joinErrors(first, second error) error {
	if first == nil {
		return second
	}
	if second == nil {
		return first
	}
	return errors.Join(first, second)
}

func operationOf(hostFailure *HostError) string {
	if hostFailure == nil {
		return ""
	}
	return hostFailure.Operation
}

func runtimeError(position SourcePosition, message string) error {
	if position.Line < 1 || position.Column < 1 {
		position = SourcePosition{Line: 1, Column: 1}
	}
	return &runtimeFailure{diagnostic: Diagnostic{
		Message: message,
		Line:    position.Line,
		Column:  position.Column,
	}}
}

func unsupportedStatement(name string, position SourcePosition) error {
	return runtimeError(position, fmt.Sprintf("O comando %q ainda não foi implementado pelo interpretador.", name))
}

func runtimeOperandTypeError(position SourcePosition, operator Token, expected, actual TypeName) error {
	return runtimeError(
		position,
		fmt.Sprintf("O operador %q exige um valor do tipo %s durante a execução, mas recebeu %s.", operatorName(operator), expected, actual),
	)
}

func runtimeBinaryTypeError(position SourcePosition, operator Token, expected, left, right TypeName) error {
	return runtimeError(
		position,
		fmt.Sprintf("O operador %q exige valores do tipo %s durante a execução, mas recebeu %s e %s.", operatorName(operator), expected, left, right),
	)
}

func nonFiniteResultError(position SourcePosition, operator Token) error {
	return runtimeError(
		position,
		fmt.Sprintf("O resultado do operador %q não é um número finito suportado.", operatorName(operator)),
	)
}

func valuePointer(value *Value) *Value {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
