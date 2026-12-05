package language

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// InputRequest describes one complete value requested by leia. Read returns
// the input without a transport line terminator; terminal adapters remove it.
type InputRequest struct {
	Name          string
	CanonicalName string
	Type          TypeName
	Position      SourcePosition
}

// Host isolates the interpreter from terminals, networks, and user interfaces.
type Host struct {
	Read  func(context.Context, InputRequest) (string, error)
	Write func(context.Context, string) error
	Emit  func(context.Context, Event) error

	// Zero leaves the limit unset for hosts such as the CLI.
	MaxSteps     int
	MaxTextBytes int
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

var (
	ErrReadCallbackMissing  = errors.New("o host não forneceu a função Read necessária para obter entrada")
	ErrWriteCallbackMissing = errors.New("o host não forneceu a função Write necessária para produzir saída")
	ErrStepLimit            = errors.New("a execução atingiu o limite de passos")
	ErrTextLimit            = errors.New("a execução atingiu o limite de tamanho do texto")
)

const readOperation = "obter entrada com Read"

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
	result, _ := parseSource(source, nil)
	if !result.hasValidSyntax() {
		return result
	}
	result.SemanticDiagnostics = Analyze(result.Program)
	if len(result.SemanticDiagnostics) != 0 {
		return result
	}

	execution := Execute(ctx, result.Program, host)
	execution.LexicalDiagnostics = result.LexicalDiagnostics
	execution.SyntacticDiagnostics = result.SyntacticDiagnostics
	execution.SemanticDiagnostics = result.SemanticDiagnostics
	return execution
}

// SourceCheck keeps the parsed program and the diagnostics shown in the editor.
type SourceCheck struct {
	Program              *Program
	LexicalDiagnostics   []SourceDiagnostic
	SyntacticDiagnostics []SourceDiagnostic
	SemanticDiagnostics  []SourceDiagnostic
}

// Check reports static editor diagnostics, including errors in commands
// recovered from an incomplete program.
func Check(source string) SourceCheck {
	hints := make(diagnosticHints)
	result, missingBlockColons := parseSource(source, hints)
	if result.hasValidSyntax() {
		result.SemanticDiagnostics = analyzeProgramStatements(result.Program.Statements, nil, hints)
	} else if result.Program != nil {
		result.SemanticDiagnostics = analyzeRecoveredStatements(
			result.Program.Statements, result.LexicalDiagnostics, result.SyntacticDiagnostics, missingBlockColons, hints,
		)
	}

	return SourceCheck{
		Program:              result.Program,
		LexicalDiagnostics:   sourceDiagnostics(result.LexicalDiagnostics, hints),
		SyntacticDiagnostics: sourceDiagnostics(result.SyntacticDiagnostics, hints),
		SemanticDiagnostics:  sourceDiagnostics(result.SemanticDiagnostics, hints),
	}
}

func parseSource(source string, hints diagnosticHints) (ExecutionResult, map[int]struct{}) {
	lexer := NewLexer(source)
	lexer.hints = hints
	tokens, lexicalDiagnostics := lexer.ScanTokens()
	parser := NewParser(tokens)
	parser.hints = hints
	program, syntacticDiagnostics := parser.ParseProgram()
	return ExecutionResult{
		Program:              program,
		LexicalDiagnostics:   lexicalDiagnostics,
		SyntacticDiagnostics: syntacticDiagnostics,
	}, parser.missingBlockColons
}

func (r ExecutionResult) hasValidSyntax() bool {
	return r.Program != nil && r.Program.Valid &&
		len(r.LexicalDiagnostics) == 0 && len(r.SyntacticDiagnostics) == 0
}

// Execute traverses an AST directly. Its precondition is stronger than
// Program.Valid: callers must already have preserved lexical diagnostics and
// obtained no syntactic or semantic diagnostics. Run enforces this contract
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

	runner := &interpreter{ctx: ctx, host: host}
	runner.environment = runner.newEnvironment(nil)
	if err := runner.checkContext(program.Position); err != nil {
		return runner.finishFailure(result, err)
	}
	runner.functions = make(map[string]*FunctionStatement)
	runner.activeFunctions = make(map[*FunctionStatement]bool)
	for _, statement := range program.Statements {
		if f, ok := statement.(*FunctionStatement); ok {
			runner.functions[f.CanonicalName] = f
		}
	}
	if err := runner.emit(Event{
		Category: EventExecutionStarted,
		Position: program.Position,
	}); err != nil {
		return runner.finishFailure(result, err)
	}
	result.Started = true

	outcome := runner.executeStatements(program.Statements)
	if outcome.err != nil {
		return runner.finishFailure(result, outcome.err)
	}
	if outcome.flow == statementFlowBreak {
		return runner.finishFailure(result, runtimeError(
			outcome.position,
			"O comando 'pare' não encontrou um laço em execução para interromper.",
		))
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
	functions       map[string]*FunctionStatement
	activeFunctions map[*FunctionStatement]bool
	ctx             context.Context
	host            Host
	environment     *Environment
	loops           []*loopFrame
	steps           int
	nextScope       int
	failureScope    []int
}

type statementFlow uint8

const (
	statementFlowNext statementFlow = iota
	statementFlowBreak
	statementFlowReturn
)

// statementOutcome keeps language control flow separate from execution
// failures. The zero value represents normal continuation.
type statementOutcome struct {
	value    *Value
	flow     statementFlow
	position SourcePosition
	err      error
}

type loopFrame struct {
	kind      LoopKind
	position  SourcePosition
	iteration int
}

func outcomeFromError(err error) statementOutcome {
	return statementOutcome{err: err}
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

func (i *interpreter) executeStatements(statements []Statement) statementOutcome {
	for _, statement := range statements {
		outcome := i.executeStatement(statement)
		if outcome.err != nil {
			i.recordFailureScope(outcome.err)
		}
		if outcome.err != nil || outcome.flow != statementFlowNext {
			return outcome
		}
	}
	return statementOutcome{}
}

func (i *interpreter) executeStatement(statement Statement) statementOutcome {
	if statement == nil {
		return outcomeFromError(runtimeError(SourcePosition{Line: 1, Column: 1}, "A AST contém um comando ausente e não pode ser executada."))
	}
	if err := i.takeStep(statement.NodePosition()); err != nil {
		return outcomeFromError(err)
	}

	switch node := statement.(type) {
	case *VariableDeclaration:
		return outcomeFromError(i.executeDeclaration(node))
	case *Assignment:
		return outcomeFromError(i.executeAssignment(node))
	case *ShowStatement:
		return outcomeFromError(i.executeShow(node))
	case *ReadStatement:
		return outcomeFromError(i.executeRead(node))
	case *IfStatement:
		return i.executeIf(node)
	case *ForStatement:
		return i.executeFor(node)
	case *WhileStatement:
		return i.executeWhile(node)
	case *RepeatStatement:
		return i.executeRepeat(node)
	case *FunctionStatement:
		return statementOutcome{} // Declarations were registered before the first command.
	case *ReturnStatement:
		out := statementOutcome{flow: statementFlowReturn, position: node.Position}
		if node.Value != nil {
			v, err := i.evaluate(node.Value)
			if err != nil {
				return outcomeFromError(err)
			}
			out.value = &v
		}
		return out
	case *CallStatement:
		_, err := i.call(node.Call)
		return outcomeFromError(err)
	case *ChoiceStatement:
		return i.executeChoice(node)
	case *BreakStatement:
		return i.executeBreak(node)
	default:
		return outcomeFromError(runtimeError(statement.NodePosition(), "Este comando ainda não pode ser executado pelo interpretador."))
	}
}

func (i *interpreter) executeIf(statement *IfStatement) statementOutcome {
	selected, err := i.evaluateDecisionCondition(
		statement.Condition,
		statement.Position,
		DecisionBranchIf,
		0,
	)
	if err != nil {
		return outcomeFromError(err)
	}
	if selected {
		if err := i.emitDecisionBranch(statement.Position, statement.Position, DecisionBranchIf, 0); err != nil {
			return outcomeFromError(err)
		}
		return i.executeBlock(statement.Then)
	}

	for index, clause := range statement.ElseIfs {
		if clause == nil {
			return outcomeFromError(runtimeError(statement.Position, "A AST contém um ramo 'senao se' ausente e não pode ser executada."))
		}
		elseIfIndex := index + 1
		selected, err = i.evaluateDecisionCondition(
			clause.Condition,
			statement.Position,
			DecisionBranchElseIf,
			elseIfIndex,
		)
		if err != nil {
			return outcomeFromError(err)
		}
		if selected {
			if err := i.emitDecisionBranch(clause.Position, statement.Position, DecisionBranchElseIf, elseIfIndex); err != nil {
				return outcomeFromError(err)
			}
			return i.executeBlock(clause.Body)
		}
	}

	if statement.Else != nil {
		if err := i.emitDecisionBranch(statement.ElsePosition, statement.Position, DecisionBranchElse, 0); err != nil {
			return outcomeFromError(err)
		}
		return i.executeBlock(statement.Else)
	}

	return outcomeFromError(i.emitDecisionBranch(statement.Position, statement.Position, DecisionBranchNone, 0))
}

func (i *interpreter) evaluateDecisionCondition(
	condition Expression,
	decisionPosition SourcePosition,
	branch DecisionBranch,
	elseIfIndex int,
) (bool, error) {
	value, err := i.evaluate(condition)
	if err != nil {
		return false, err
	}
	if value.Type != TypeLogical {
		return false, runtimeError(
			condition.NodePosition(),
			fmt.Sprintf("A condição de %q precisa produzir um valor do tipo logico durante a execução, mas produziu %s.", branch, value.Type),
		)
	}
	if err := i.emit(Event{
		Category: EventDecisionCondition,
		Position: condition.NodePosition(),
		Condition: &DecisionConditionEventData{
			DecisionPosition: decisionPosition,
			Branch:           branch,
			ElseIfIndex:      elseIfIndex,
			Result:           value.Logical,
		},
	}); err != nil {
		return false, err
	}
	return value.Logical, nil
}

func (i *interpreter) emitDecisionBranch(
	position SourcePosition,
	decisionPosition SourcePosition,
	branch DecisionBranch,
	elseIfIndex int,
) error {
	return i.emit(Event{
		Category: EventDecisionBranch,
		Position: position,
		Decision: &DecisionBranchEventData{
			DecisionPosition: decisionPosition,
			Branch:           branch,
			ElseIfIndex:      elseIfIndex,
		},
	})
}

func (i *interpreter) executeBlock(block *Block) statementOutcome {
	if block == nil {
		return outcomeFromError(runtimeError(SourcePosition{Line: 1, Column: 1}, "A AST contém um bloco ausente e não pode ser executada."))
	}
	outer := i.environment
	i.environment = i.newEnvironment(outer)
	defer func() {
		i.environment = outer
	}()
	return i.executeStatements(block.Statements)
}

func (i *interpreter) executeFor(statement *ForStatement) (outcome statementOutcome) {
	startValue, err := i.evaluate(statement.Start)
	if err != nil {
		return outcomeFromError(err)
	}
	start, err := validateForLimit(startValue, statement.Start.NodePosition(), "início")
	if err != nil {
		return outcomeFromError(err)
	}

	endValue, err := i.evaluate(statement.End)
	if err != nil {
		return outcomeFromError(err)
	}
	end, err := validateForLimit(endValue, statement.End.NodePosition(), "fim")
	if err != nil {
		return outcomeFromError(err)
	}

	step := 1.0
	direction := ForDirectionIncreasing
	if start > end {
		step = -1
		direction = ForDirectionDecreasing
	}
	if err := i.emit(Event{
		Category: EventForRange,
		Position: statement.Position,
		ForRange: &ForRangeEventData{
			Loop:              LoopKindFor,
			LoopPosition:      statement.Position,
			IteratorName:      statement.Iterator,
			IteratorCanonical: statement.IteratorCanonical,
			StartPosition:     statement.Start.NodePosition(),
			EndPosition:       statement.End.NodePosition(),
			Start:             numberValue(start),
			End:               numberValue(end),
			Step:              numberValue(step),
			Direction:         direction,
		},
	}); err != nil {
		return outcomeFromError(err)
	}

	outer := i.environment
	i.environment = i.newEnvironment(outer)
	defer func() {
		i.recordFailureScope(outcome.err)
		i.environment = outer
	}()

	initial := numberValue(start)
	iterator, err := i.environment.define(
		statement.Iterator,
		statement.IteratorCanonical,
		TypeNumber,
		&initial,
	)
	if err != nil {
		return outcomeFromError(runtimeError(statement.Position, err.Error()))
	}
	iterator.ForIterator = true

	frame := &loopFrame{
		kind:     LoopKindFor,
		position: statement.Position,
	}
	i.loops = append(i.loops, frame)
	defer func() {
		i.loops = i.loops[:len(i.loops)-1]
	}()

	current := start
	iterations := 0
	for {
		if err := i.checkContext(statement.Position); err != nil {
			return outcomeFromError(err)
		}

		iterations++
		frame.iteration = iterations
		iterator.Value = numberValue(current)
		if err := i.emitBinding(iterator, Event{
			Category: EventLoopIteration,
			Position: statement.Position,
			LoopIteration: &LoopIterationEventData{
				Loop:         frame.kind,
				LoopPosition: frame.position,
				Iteration:    iterations,
				Iterator: &ForIteratorEventData{
					Name:          iterator.Name,
					CanonicalName: iterator.CanonicalName,
					Value:         iterator.Value,
				},
			},
		}); err != nil {
			return outcomeFromError(err)
		}
		if err := i.checkContext(statement.Position); err != nil {
			return outcomeFromError(err)
		}

		outcome := i.executeBlock(statement.Body)
		if outcome.err != nil || outcome.flow == statementFlowReturn {
			return outcome
		}
		if outcome.flow == statementFlowBreak {
			if err := i.emitLoopExit(frame, LoopExitBreak, iterations, 0); err != nil {
				return outcomeFromError(err)
			}
			return statementOutcome{}
		}
		if current == end {
			return outcomeFromError(i.emitLoopExit(
				frame,
				LoopExitRangeComplete,
				iterations,
				0,
			))
		}

		next, err := advanceForIterator(current, step, statement.Position)
		if err != nil {
			return outcomeFromError(err)
		}
		current = next
	}
}

func validateForLimit(value Value, position SourcePosition, label string) (float64, error) {
	if value.Type != TypeNumber {
		return 0, runtimeError(
			position,
			fmt.Sprintf("O %s do intervalo de 'para' precisa produzir um valor do tipo numero durante a execução, mas produziu %s.", label, value.Type),
		)
	}
	if !isFiniteNumber(value.Number) {
		return 0, runtimeError(position, fmt.Sprintf("O %s do intervalo de 'para' precisa ser um número finito.", label))
	}
	if math.Trunc(value.Number) != value.Number {
		return 0, runtimeErrorWithHint(
			position,
			fmt.Sprintf("O %s do intervalo de 'para' precisa ser um número inteiro, mas recebeu %s.", label, strconv.FormatFloat(value.Number, 'f', -1, 64)),
			DiagnosticHint{Code: "fractional_for_bound", Message: "Use números sem parte decimal no início e no fim do intervalo de para.", Example: "para i em 1..3:\n    escreva i"},
		)
	}
	return value.Number, nil
}

func advanceForIterator(current, step float64, position SourcePosition) (float64, error) {
	next := current + step
	if !isFiniteNumber(next) {
		return 0, runtimeError(position, "O contador de 'para' não pode avançar porque o próximo valor numérico não é finito.")
	}
	if next == current {
		return 0, runtimeError(
			position,
			"O contador de 'para' não pode avançar uma unidade devido ao limite de precisão do tipo numero.",
		)
	}
	if next-current != step {
		return 0, runtimeError(
			position,
			"O contador de 'para' não pode representar exatamente o avanço de uma unidade devido ao limite de precisão do tipo numero.",
		)
	}
	return next, nil
}

func (i *interpreter) executeWhile(statement *WhileStatement) statementOutcome {
	frame := &loopFrame{
		kind:     LoopKindWhile,
		position: statement.Position,
	}
	i.loops = append(i.loops, frame)
	defer func() {
		i.loops = i.loops[:len(i.loops)-1]
	}()

	conditionEvaluations := 0
	iterations := 0
	for {
		if err := i.checkContext(statement.Position); err != nil {
			return outcomeFromError(err)
		}

		conditionEvaluations++
		condition, err := i.evaluateLoopCondition(statement.Condition, frame, conditionEvaluations)
		if err != nil {
			return outcomeFromError(err)
		}

		if !condition {
			return outcomeFromError(i.emitLoopExit(
				frame,
				LoopExitConditionFalse,
				iterations,
				conditionEvaluations,
			))
		}

		iterations++
		frame.iteration = iterations
		if err := i.checkContext(statement.Position); err != nil {
			return outcomeFromError(err)
		}
		if err := i.emit(Event{
			Category: EventLoopIteration,
			Position: statement.Position,
			LoopIteration: &LoopIterationEventData{
				Loop:         frame.kind,
				LoopPosition: frame.position,
				Iteration:    iterations,
			},
		}); err != nil {
			return outcomeFromError(err)
		}

		outcome := i.executeBlock(statement.Body)
		if outcome.err != nil || outcome.flow == statementFlowReturn {
			return outcome
		}
		if outcome.flow == statementFlowBreak {
			if err := i.emitLoopExit(frame, LoopExitBreak, iterations, conditionEvaluations); err != nil {
				return outcomeFromError(err)
			}
			return statementOutcome{}
		}
	}
}

func (i *interpreter) executeRepeat(statement *RepeatStatement) statementOutcome {
	frame := &loopFrame{
		kind:     LoopKindRepeat,
		position: statement.Position,
	}
	i.loops = append(i.loops, frame)
	defer func() {
		i.loops = i.loops[:len(i.loops)-1]
	}()

	conditionEvaluations := 0
	iterations := 0
	for {
		if err := i.checkContext(statement.Position); err != nil {
			return outcomeFromError(err)
		}

		iterations++
		frame.iteration = iterations
		if err := i.emit(Event{
			Category: EventLoopIteration,
			Position: statement.Position,
			LoopIteration: &LoopIterationEventData{
				Loop:         frame.kind,
				LoopPosition: frame.position,
				Iteration:    iterations,
			},
		}); err != nil {
			return outcomeFromError(err)
		}

		condition, outcome := i.executeRepeatIteration(statement, frame, &conditionEvaluations)
		if outcome.err != nil || outcome.flow == statementFlowReturn {
			return outcome
		}
		if outcome.flow == statementFlowBreak {
			if err := i.emitLoopExit(frame, LoopExitBreak, iterations, conditionEvaluations); err != nil {
				return outcomeFromError(err)
			}
			return statementOutcome{}
		}
		if !condition {
			return outcomeFromError(i.emitLoopExit(
				frame,
				LoopExitConditionFalse,
				iterations,
				conditionEvaluations,
			))
		}
	}
}

// executeRepeatIteration keeps the iteration environment alive while the
// final condition is evaluated. This mirrors the semantic scope: declarations
// from the body are visible to that condition, but not after the iteration.
func (i *interpreter) executeRepeatIteration(
	statement *RepeatStatement,
	frame *loopFrame,
	conditionEvaluations *int,
) (_ bool, outcome statementOutcome) {
	if statement.Body == nil {
		return false, outcomeFromError(runtimeError(
			statement.Position,
			"A AST contém um bloco de 'repita' ausente e não pode ser executada.",
		))
	}

	outer := i.environment
	i.environment = i.newEnvironment(outer)
	defer func() {
		i.recordFailureScope(outcome.err)
		i.environment = outer
	}()

	outcome = i.executeStatements(statement.Body.Statements)
	if outcome.err != nil || outcome.flow != statementFlowNext {
		return false, outcome
	}
	if err := i.checkContext(statement.Condition.NodePosition()); err != nil {
		return false, outcomeFromError(err)
	}

	*conditionEvaluations = *conditionEvaluations + 1
	condition, err := i.evaluateLoopCondition(statement.Condition, frame, *conditionEvaluations)
	if err != nil {
		return false, outcomeFromError(err)
	}
	return condition, statementOutcome{}
}

func (i *interpreter) evaluateLoopCondition(
	condition Expression,
	frame *loopFrame,
	conditionEvaluation int,
) (bool, error) {
	value, err := i.evaluate(condition)
	if err != nil {
		return false, err
	}
	if value.Type != TypeLogical {
		return false, runtimeError(
			condition.NodePosition(),
			fmt.Sprintf("A condição de %q precisa produzir um valor do tipo logico durante a execução, mas produziu %s.", frame.kind, value.Type),
		)
	}
	if err := i.emit(Event{
		Category: EventLoopCondition,
		Position: condition.NodePosition(),
		LoopCondition: &LoopConditionEventData{
			Loop:                frame.kind,
			LoopPosition:        frame.position,
			ConditionEvaluation: conditionEvaluation,
			Result:              value.Logical,
		},
	}); err != nil {
		return false, err
	}
	return value.Logical, nil
}

func (i *interpreter) executeBreak(statement *BreakStatement) statementOutcome {
	if len(i.loops) == 0 {
		return outcomeFromError(runtimeError(
			statement.Position,
			"O comando 'pare' não encontrou um laço em execução para interromper.",
		))
	}
	frame := i.loops[len(i.loops)-1]
	if err := i.emit(Event{
		Category: EventLoopBreak,
		Position: statement.Position,
		LoopBreak: &LoopBreakEventData{
			Loop:         frame.kind,
			LoopPosition: frame.position,
			Iteration:    frame.iteration,
		},
	}); err != nil {
		return outcomeFromError(err)
	}
	return statementOutcome{
		flow:     statementFlowBreak,
		position: statement.Position,
	}
}

func (i *interpreter) emitLoopExit(
	frame *loopFrame,
	reason LoopExitReason,
	iterations int,
	conditionEvaluations int,
) error {
	return i.emit(Event{
		Category: EventLoopExit,
		Position: frame.position,
		LoopExit: &LoopExitEventData{
			Loop:                 frame.kind,
			LoopPosition:         frame.position,
			Reason:               reason,
			Iterations:           iterations,
			ConditionEvaluations: conditionEvaluations,
		},
	})
}

func (i *interpreter) executeDeclaration(declaration *VariableDeclaration) error {
	if len(declaration.Dimensions) > 0 {
		return i.declareCollection(declaration)
	}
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
	return i.emitBinding(variable, Event{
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
	if len(assignment.Indices) > 0 {
		cell, err := i.resolveCell(assignment.Name, assignment.CanonicalName, assignment.Indices, assignment.Position)
		if err != nil {
			return err
		}
		v, err := i.evaluate(assignment.Value)
		if err != nil {
			return err
		}
		_, err = i.storeCell(cell, v, assignment.Position)
		return err
	}
	variable, exists := i.environment.resolve(assignment.Name, assignment.CanonicalName)
	if !exists {
		return runtimeError(assignment.Position, fmt.Sprintf("A variável %q não existe no ambiente de execução.", assignment.Name))
	}
	if variable.ForIterator {
		return runtimeError(
			assignment.Position,
			fmt.Sprintf("O contador %q é controlado pelo laço para e não pode receber uma atribuição.", assignment.Name),
		)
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
	return i.emitBinding(variable, Event{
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

func (i *interpreter) executeRead(statement *ReadStatement) error {
	position := readTargetPosition(statement)
	variable, exists := i.environment.resolve(statement.Name, statement.CanonicalName)
	if !exists {
		return runtimeError(position, fmt.Sprintf("A variável %q não existe no ambiente de execução.", statement.Name))
	}
	if variable.ForIterator {
		return runtimeError(
			position,
			fmt.Sprintf("O contador %q é controlado pelo laço para e não pode receber entrada com leia.", statement.Name),
		)
	}
	if variable.Type == unknownType {
		return runtimeError(position, fmt.Sprintf("A variável %q não possui um tipo de execução definido para 'leia'.", statement.Name))
	}

	name := variable.Name
	var cell *collectionCell
	var indices []int64
	if len(statement.Indices) > 0 {
		var err error
		cell, err = i.resolveCell(statement.Name, statement.CanonicalName, statement.Indices, position)
		if err != nil {
			return err
		}
		name = cell.label()
		if i.host.Emit != nil {
			indices = cell.indices()
		}
	}
	request := InputRequest{
		Name:          name,
		CanonicalName: variable.CanonicalName,
		Type:          variable.Type,
		Position:      position,
	}
	if err := i.emitBinding(variable, Event{
		Category: EventReadRequested,
		Position: position,
		ReadRequest: &ReadRequestEventData{
			Indices:       slices.Clone(indices),
			Name:          request.Name,
			CanonicalName: request.CanonicalName,
			Type:          request.Type,
		},
	}); err != nil {
		return err
	}

	input, err := i.read(request)
	if err != nil {
		return err
	}
	value, err := convertInputValue(input, variable.Type)
	if err != nil {
		return runtimeErrorWithHint(
			position,
			fmt.Sprintf("A entrada recebida para a variável %q não é válida para o tipo %s: %v.", name, variable.Type, err),
			inputTypeHint(variable.Type),
		)
	}
	if err := i.checkContext(position); err != nil {
		return err
	}

	var previous *Value
	if cell != nil {
		previous, err = i.storeCell(cell, value, position)
		if err != nil {
			return err
		}
	} else {
		_, previous, err = i.environment.assign(statement.Name, statement.CanonicalName, value)
		if err != nil {
			return runtimeError(position, err.Error())
		}
	}
	return i.emitBinding(variable, Event{
		Category: EventReadCompleted,
		Position: position,
		Read: &ReadEventData{
			Indices:               slices.Clone(indices),
			Name:                  name,
			CanonicalName:         variable.CanonicalName,
			Type:                  variable.Type,
			Input:                 input,
			Value:                 value,
			PreviouslyInitialized: previous != nil,
			PreviousValue:         previous,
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
		return runtimeError(statement.Expression.NodePosition(), fmt.Sprintf("Não foi possível formatar o valor de 'escreva': %v.", err))
	}
	if len(statement.Additional) > 0 {
		var line strings.Builder
		line.WriteString(formatted)
		for _, expr := range statement.Additional {
			next, err := i.evaluate(expr)
			if err != nil {
				return err
			}
			part, err := FormatValue(next)
			if err != nil {
				return runtimeError(expr.NodePosition(), err.Error())
			}
			if limit := i.host.MaxTextBytes; limit > 0 && len(part)+1 > limit-line.Len() {
				return &HostError{Operation: "preparar saída", Position: statement.Position, Err: ErrTextLimit}
			}
			line.WriteByte(' ')
			line.WriteString(part)
		}
		formatted = line.String()
		value = textValue(formatted)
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
	if err := i.takeStep(expression.NodePosition()); err != nil {
		return Value{}, err
	}

	switch node := expression.(type) {
	case *IndexedExpression:
		return i.readCell(node)
	case *CallExpression:
		return i.call(node)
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
		if limit := i.host.MaxTextBytes; limit > 0 && len(literal.Value) > limit {
			return Value{}, &HostError{Operation: "preparar texto", Position: literal.Position, Err: ErrTextLimit}
		}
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
		var fragment string
		switch node := part.(type) {
		case *StringTextPart:
			fragment = node.Value
		case *StringIdentifierPart:
			value, err := i.evaluateIdentifier(node.Name, node.CanonicalName, node.Position)
			if err != nil {
				return Value{}, err
			}
			formatted, err := FormatValue(value)
			if err != nil {
				return Value{}, runtimeError(node.Position, fmt.Sprintf("Não foi possível interpolar %q: %v.", node.Name, err))
			}
			fragment = formatted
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
			fragment = formatted
		default:
			return Value{}, runtimeError(part.NodePosition(), "Esta parte da interpolação ainda não pode ser executada.")
		}
		if limit := i.host.MaxTextBytes; limit > 0 && len(fragment) > limit-result.Len() {
			return Value{}, &HostError{Operation: "preparar texto", Position: part.NodePosition(), Err: ErrTextLimit}
		}
		result.WriteString(fragment)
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
			return Value{}, runtimeErrorWithHint(position, "Não é possível dividir um número por zero.", DiagnosticHint{
				Code: "division_by_zero", Message: "O número depois de / precisa ser diferente de zero. Confira o valor usado antes da divisão.", Example: "var divisor = 2\nescreva 10 / divisor",
			})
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

func (i *interpreter) read(request InputRequest) (string, error) {
	if err := i.checkContext(request.Position); err != nil {
		return "", err
	}
	if i.host.Read == nil {
		return "", &HostError{Operation: readOperation, Position: request.Position, Err: ErrReadCallbackMissing}
	}
	input, callbackError := i.host.Read(i.ctx, request)
	if err := callbackResult(i.ctx, callbackError, readOperation, request.Position, true); err != nil {
		return "", err
	}
	return input, nil
}

func (i *interpreter) newEnvironment(parent *Environment) *Environment {
	env := NewEnvironment(parent)
	if i.host.Emit == nil {
		return env
	}
	i.nextScope++
	env.scope = i.nextScope
	if parent == nil {
		env.scopePath = []int{env.scope}
	} else {
		env.scopePath = make([]int, len(parent.scopePath)+1)
		copy(env.scopePath, parent.scopePath)
		env.scopePath[len(parent.scopePath)] = env.scope
	}
	return env
}

// Keep the innermost path available after the failing scope has unwound.
func (i *interpreter) recordFailureScope(err error) {
	if err != nil && i.failureScope == nil {
		i.failureScope = i.environment.scopePath
	}
}

func (i *interpreter) emitBinding(variable *RuntimeVariable, event Event) error {
	if variable.scope != 0 {
		event.BindingScope = variable.scope
		event.CanonicalName = symbolKey(variable.Name, variable.CanonicalName)
	}
	return i.emit(event)
}

func (i *interpreter) emit(event Event) error {
	if err := i.checkContext(event.Position); err != nil {
		return err
	}
	if i.host.Emit == nil {
		return i.checkContext(event.Position)
	}
	event.ScopePath = slices.Clone(i.environment.scopePath)
	callbackError := i.host.Emit(i.ctx, event)
	return callbackResult(
		i.ctx,
		callbackError,
		"emitir evento",
		event.Position,
		callbackError == nil,
	)
}

func (i *interpreter) takeStep(position SourcePosition) error {
	if err := i.checkContext(position); err != nil {
		return err
	}
	if i.host.MaxSteps > 0 {
		if i.steps == i.host.MaxSteps {
			return &HostError{Operation: "interpretar o programa", Position: position, Err: ErrStepLimit}
		}
		i.steps++
	}
	return nil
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
	scope := i.failureScope
	if scope == nil {
		scope = i.environment.scopePath
	}
	event.ScopePath = slices.Clone(scope)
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
	return runtimeErrorWithHint(position, message, DiagnosticHint{})
}

func runtimeErrorWithHint(position SourcePosition, message string, hint DiagnosticHint) error {
	if position.Line < 1 || position.Column < 1 {
		position = SourcePosition{Line: 1, Column: 1}
	}
	issue := Diagnostic{
		Message: message,
		Line:    position.Line,
		Column:  position.Column,
	}
	if hint.Code != "" {
		issue.Hint = &hint
	}
	return &runtimeFailure{diagnostic: issue}
}

func inputTypeHint(kind TypeName) DiagnosticHint {
	switch kind {
	case TypeNumber:
		return DiagnosticHint{Code: "invalid_number_input", Message: "Digite um número. Para decimais, use ponto no lugar de vírgula.", Example: "12.5"}
	case TypeLogical:
		return DiagnosticHint{Code: "invalid_logical_input", Message: "Digite exatamente verdadeiro ou falso, com letras minúsculas.", Example: "verdadeiro"}
	default:
		return DiagnosticHint{}
	}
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
