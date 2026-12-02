package language

import (
	"fmt"
	"slices"
)

const unknownType TypeName = ""

// initializationState belongs to one reachable control-flow path. Symbol
// pointers, rather than names, keep declarations from distinct scopes apart.
type initializationState map[*Symbol]bool

func newInitializationState() initializationState {
	return make(initializationState)
}

func (s initializationState) clone() initializationState {
	clone := make(initializationState, len(s))
	for symbol, initialized := range s {
		clone[symbol] = initialized
	}
	return clone
}

func (s initializationState) with(symbol *Symbol, initialized bool) initializationState {
	result := s.clone()
	result[symbol] = initialized
	return result
}

func (s initializationState) without(symbols []*Symbol) initializationState {
	result := s.clone()
	for _, symbol := range symbols {
		delete(result, symbol)
	}
	return result
}

func (s initializationState) isInitialized(symbol *Symbol) bool {
	initialized, tracked := s[symbol]
	if tracked {
		return initialized
	}
	return symbol.Initialized
}

// mergeInitializationStates computes definite initialization: a symbol is
// initialized only when it is initialized in every reachable input state.
func mergeInitializationStates(states []initializationState) initializationState {
	if len(states) == 0 {
		return newInitializationState()
	}

	merged := states[0].clone()
	for symbol, initialized := range merged {
		if !initialized {
			continue
		}
		for _, state := range states[1:] {
			initializedOnPath, tracked := state[symbol]
			if !tracked || !initializedOnPath {
				merged[symbol] = false
				break
			}
		}
	}
	return merged
}

// flowResult separates the state of paths that reach the following command
// from paths transferred to the nearest loop exit by pare.
type flowResult struct {
	state       initializationState
	continues   bool
	breakStates []initializationState
}

func continuingFlow(state initializationState) flowResult {
	return flowResult{state: state, continues: true}
}

// Analyze performs name resolution, primitive type checking, path-sensitive
// initialization checks, scope handling, and validation of pare over an AST
// already approved by the parser. Callers must first reject lexical and syntax
// diagnostics; Analyze cannot observe lexical diagnostics through Program.
//
// A nil program or one with Valid == false is refused with one stage-level
// diagnostic at the fallback position 1:1. The partial tree is not traversed.
// Valid programs are assumed to be well-formed according to the parser's AST
// contract. Analyze does not execute or mutate the program, including Valid.
func Analyze(program *Program) []Diagnostic {
	if program == nil {
		return []Diagnostic{{
			Message: "A análise semântica não foi realizada porque a AST do programa não foi fornecida.",
			Line:    1,
			Column:  1,
		}}
	}
	if !program.Valid {
		return []Diagnostic{{
			Message: "A análise semântica não foi realizada porque a AST possui erros sintáticos.",
			Line:    1,
			Column:  1,
		}}
	}

	return analyzeProgramStatements(program.Statements, nil, nil)
}

// Editor feedback can use statements retained by the parser after recovery.
// Prefer the original error on a damaged line over consequences of recovery.
func analyzeRecoveredStatements(statements []Statement, lexical, syntactic []Diagnostic, missingBlockColons map[int]struct{}, hints diagnosticHints) []Diagnostic {
	damaged := make(map[int]bool, len(lexical)+len(syntactic))
	for _, issue := range lexical {
		damaged[issue.Line] = true
	}
	for index, issue := range syntactic {
		if _, missingDelimiter := missingBlockColons[index]; !missingDelimiter {
			damaged[issue.Line] = true
		}
	}
	return slices.DeleteFunc(analyzeProgramStatements(statements, damaged, hints), func(issue Diagnostic) bool {
		return damaged[issue.Line]
	})
}

func analyzeProgramStatements(statements []Statement, damagedLines map[int]bool, hints diagnosticHints) []Diagnostic {
	analyzer := &semanticAnalyzer{symbols: newSymbolTable(), damagedLines: damagedLines, hints: hints}
	analyzer.collectFunctions(statements)
	analyzer.analyzeStatements(statements, newInitializationState(), true)
	analyzer.checkCallCycles(statements)
	return analyzer.diagnostics
}

type semanticAnalyzer struct {
	functions    map[string]*FunctionStatement
	function     *FunctionStatement
	calls        map[*FunctionStatement][]*CallExpression
	symbols      *symbolTable
	diagnostics  []Diagnostic
	hints        diagnosticHints
	loopDepth    int
	damagedLines map[int]bool
}

func (a *semanticAnalyzer) analyzeStatements(
	statements []Statement,
	state initializationState,
	reachable bool,
) flowResult {
	current := state.clone()
	detached := current.clone()
	continues := reachable
	var breakStates []initializationState

	for _, statement := range statements {
		if continues {
			result := a.analyzeStatement(statement, current, true)
			breakStates = append(breakStates, result.breakStates...)
			current = result.state
			continues = result.continues
			if !continues {
				detached = current.clone()
			}
			continue
		}

		// Unreachable commands are still checked for names and types. Their
		// flow effects, including pare, are intentionally discarded.
		result := a.analyzeStatement(statement, detached, false)
		detached = result.state
	}

	return flowResult{
		state:       current,
		continues:   continues,
		breakStates: breakStates,
	}
}

func (a *semanticAnalyzer) analyzeStatement(
	statement Statement,
	state initializationState,
	reachable bool,
) flowResult {
	switch node := statement.(type) {
	case *VariableDeclaration:
		if node != nil {
			return continuingFlow(a.analyzeVariableDeclaration(node, state, reachable))
		}
	case *Assignment:
		if node != nil {
			return continuingFlow(a.analyzeAssignment(node, state, reachable))
		}
	case *ReadStatement:
		if node != nil {
			return continuingFlow(a.analyzeRead(node, state, reachable))
		}
	case *ShowStatement:
		if node != nil {
			a.analyzeExpression(node.Expression, state, reachable)
			for _, e := range node.Additional {
				a.analyzeExpression(e, state, reachable)
			}
		}
	case *FunctionStatement:
		if a.function != nil || a.symbols.current.parent != nil {
			a.addDiagnostic("Declare a função no nível principal do programa.", node.Position)
		} else if a.functions[node.CanonicalName] == node {
			a.analyzeFunction(node)
		}
	case *ReturnStatement:
		return a.analyzeReturn(node, state, reachable)
	case *CallStatement:
		a.analyzeCall(node.Call, state, reachable, false)
	case *ChoiceStatement:
		return a.analyzeChoice(node, state, reachable)
	case *IfStatement:
		if node != nil {
			return a.analyzeIf(node, state, reachable)
		}
	case *ForStatement:
		if node != nil {
			return a.analyzeFor(node, state, reachable)
		}
	case *WhileStatement:
		if node != nil {
			return a.analyzeWhile(node, state, reachable)
		}
	case *RepeatStatement:
		if node != nil {
			return a.analyzeRepeat(node, state, reachable)
		}
	case *BreakStatement:
		if node != nil {
			if a.loopDepth == 0 {
				issue := a.addDiagnostic("O comando 'pare' só pode ser usado dentro de um laço.", node.Position)
				a.hints.record(issue, hintBreakOutsideLoop)
				return continuingFlow(state)
			}
			if !reachable {
				return continuingFlow(state)
			}
			return flowResult{
				state:       state.clone(),
				continues:   false,
				breakStates: []initializationState{state.clone()},
			}
		}
	}
	return continuingFlow(state)
}

func (a *semanticAnalyzer) analyzeVariableDeclaration(
	declaration *VariableDeclaration,
	state initializationState,
	reachable bool,
) initializationState {
	if declaration.Name == "" {
		return state
	}

	symbol := &Symbol{
		Name:          declaration.Name,
		CanonicalName: declaration.CanonicalName,
		Type:          unknownType,
	}
	if declaration.Type != nil {
		symbol.Type = declaration.Type.Name
	}

	if !a.symbols.declare(symbol) {
		a.addRedeclarationDiagnostic(declaration.Name, declaration.Position, hintRedeclaredVariable)
		// The visible symbol remains authoritative, but independent errors in
		// the rejected initializer are still reported.
		if declaration.Initializer != nil {
			a.analyzeExpression(declaration.Initializer, state, reachable)
		}
		return state
	}

	state = state.with(symbol, false)
	if a.damagedLines[declaration.Position.Line] {
		symbol.Invalid = true
		return state
	}
	if len(declaration.Dimensions) > 0 || declaration.Elements != nil {
		return a.analyzeCollection(declaration, symbol, state, reachable)
	}
	if declaration.Initializer == nil {
		if symbol.Type == unknownType {
			symbol.Invalid = true
			issue := a.addDiagnostic(
				fmt.Sprintf("A variável %q precisa declarar um tipo ou receber um valor inicial.", declaration.Name),
				declaration.Position,
			)
			a.hints.record(issue, hintDeclarationValue)
		}
		return state
	}

	initializerType, valid := a.analyzeExpression(declaration.Initializer, state, reachable)
	if symbol.Type != unknownType && initializerType != unknownType && symbol.Type != initializerType {
		a.addTypeMismatch(declaration.Name, symbol.Type, initializerType, declaration.Initializer.NodePosition())
		symbol.Invalid = true
		return state
	}
	if !valid {
		// The declaration exists for name recovery, but its initializer did not
		// establish a usable value. Keep any type that is independently known:
		// an explicit annotation wins, while expressions such as interpolated
		// strings can still provide their fixed result type.
		symbol.Invalid = true
		if symbol.Type == unknownType && initializerType != unknownType {
			symbol.Type = initializerType
		}
		return state
	}
	if symbol.Type == unknownType {
		symbol.Type = initializerType
		symbol.Initialized = true
		return state.with(symbol, true)
	}
	symbol.Initialized = true
	return state.with(symbol, true)
}

func (a *semanticAnalyzer) analyzeAssignment(
	assignment *Assignment,
	state initializationState,
	reachable bool,
) initializationState {
	if assignment.Name == "" {
		return state
	}

	symbol, declared := a.symbols.resolve(assignment.Name, assignment.CanonicalName)
	if len(assignment.Indices) > 0 || (declared && len(symbol.Dimensions) > 0) {
		kind, _ := a.analyzeIndexed(assignment.Name, assignment.CanonicalName, assignment.Position, assignment.Indices, state, reachable)
		if kind != unknownType {
			a.analyzeExpectedType(assignment.Value, kind, "O valor desta posição", state, reachable)
		} else {
			a.analyzeExpression(assignment.Value, state, reachable)
		}
		return state
	}
	protectedIterator := declared && symbol.ForIterator
	if a.damagedLines[assignment.Position.Line] {
		// An incomplete assignment could initialize its target on this path.
		// Defer warnings that depend on the unfinished value.
		if declared && !protectedIterator && !symbol.Invalid && reachable {
			return state.with(symbol, true)
		}
		return state
	}
	if !declared {
		a.addUndeclaredVariable(assignment.Name, assignment.Position)
	}
	if protectedIterator {
		issue := a.addDiagnostic(
			fmt.Sprintf("O contador %q é controlado pelo laço para e não pode receber uma atribuição.", assignment.Name),
			assignment.Position,
		)
		a.hints.record(issue, hintIteratorAssignment)
	}

	valueType, valid := a.analyzeExpression(assignment.Value, state, reachable)
	if !declared {
		return state
	}
	if symbol.Type != unknownType && valueType != unknownType && symbol.Type != valueType {
		position := assignment.Position
		if assignment.Value != nil {
			position = assignment.Value.NodePosition()
		}
		a.addTypeMismatch(assignment.Name, symbol.Type, valueType, position)
		return state
	}
	if protectedIterator || !valid || symbol.Type == unknownType || symbol.Invalid || !reachable {
		// A later assignment cannot repair a declaration compromised by its own
		// initializer, even when the declared type is known and compatible. The
		// counter controlled by para also keeps its loop-provided state.
		return state
	}
	return state.with(symbol, true)
}

func (a *semanticAnalyzer) analyzeRead(
	statement *ReadStatement,
	state initializationState,
	reachable bool,
) initializationState {
	if statement.Name == "" {
		return state
	}
	symbol, declared := a.symbols.resolve(statement.Name, statement.CanonicalName)
	if !declared {
		a.addUndeclaredVariable(statement.Name, readTargetPosition(statement))
		return state
	}
	if len(statement.Indices) > 0 || len(symbol.Dimensions) > 0 {
		a.analyzeIndexed(statement.Name, statement.CanonicalName, readTargetPosition(statement), statement.Indices, state, reachable)
		return state
	}
	if symbol.ForIterator {
		issue := a.addDiagnostic(
			fmt.Sprintf("O contador %q é controlado pelo laço para e não pode receber entrada com leia.", statement.Name),
			readTargetPosition(statement),
		)
		a.hints.record(issue, hintReadIterator)
		return state
	}
	if symbol.Type == unknownType {
		issue := a.addDiagnostic(
			fmt.Sprintf("A variável %q não possui um tipo definido para o comando 'leia'.", statement.Name),
			readTargetPosition(statement),
		)
		a.hints.record(issue, hintReadType)
		return state
	}
	if symbol.Invalid {
		// Reading cannot repair a declaration whose initializer was invalid.
		return state
	}
	if !reachable {
		return state
	}
	return state.with(symbol, true)
}

func (a *semanticAnalyzer) analyzeIf(
	statement *IfStatement,
	state initializationState,
	reachable bool,
) flowResult {
	a.analyzeCondition(statement.Condition, "se", state, reachable)

	var normalStates []initializationState
	var breakStates []initializationState
	remaining := reachable
	branchReachable := func(condition Expression) bool {
		// Only refine literal conditions for the new function return contract.
		if a.function != nil {
			if v, ok := literalValue(condition); ok && v.Type == TypeLogical {
				if !v.Logical {
					return false
				}
				selected := remaining
				remaining = false
				return selected
			}
		}
		return remaining
	}
	thenResult := a.analyzeBlock(statement.Then, state.clone(), branchReachable(statement.Condition))
	if thenResult.continues {
		normalStates = append(normalStates, thenResult.state)
	}
	breakStates = append(breakStates, thenResult.breakStates...)

	for _, clause := range statement.ElseIfs {
		if clause == nil {
			continue
		}
		a.analyzeCondition(clause.Condition, "senao se", state, remaining)
		clauseResult := a.analyzeBlock(clause.Body, state.clone(), branchReachable(clause.Condition))
		if clauseResult.continues {
			normalStates = append(normalStates, clauseResult.state)
		}
		breakStates = append(breakStates, clauseResult.breakStates...)
	}

	if statement.Else != nil {
		elseResult := a.analyzeBlock(statement.Else, state.clone(), remaining)
		if elseResult.continues {
			normalStates = append(normalStates, elseResult.state)
		}
		breakStates = append(breakStates, elseResult.breakStates...)
	} else if remaining {
		// Include the path on which none of the conditions holds.
		normalStates = append(normalStates, state.clone())
	}

	if len(normalStates) == 0 {
		return flowResult{state: state.clone(), breakStates: breakStates}
	}
	return flowResult{
		state:       mergeInitializationStates(normalStates),
		continues:   true,
		breakStates: breakStates,
	}
}

func (a *semanticAnalyzer) analyzeFor(
	statement *ForStatement,
	state initializationState,
	reachable bool,
) flowResult {
	a.analyzeExpectedType(statement.Start, TypeNumber, "O início do intervalo de 'para'", state, reachable)
	a.analyzeExpectedType(statement.End, TypeNumber, "O fim do intervalo de 'para'", state, reachable)

	a.symbols.beginScope()
	bodyState := state.clone()
	if statement.Iterator != "" {
		iterator := &Symbol{
			Name:          statement.Iterator,
			CanonicalName: statement.IteratorCanonical,
			Type:          TypeNumber,
			Initialized:   true,
			ForIterator:   true,
		}
		if !a.symbols.declare(iterator) {
			a.addRedeclarationDiagnostic(statement.Iterator, statement.Position, hintRedeclaredIterator)
			a.symbols.declareForRecovery(iterator)
		}
		bodyState = bodyState.with(iterator, true)
	}

	a.loopDepth++
	bodyResult := a.analyzeBlockStatements(statement.Body, bodyState, reachable)
	a.loopDepth--
	locals := a.symbols.endScope()
	bodyResult = removeSymbolsFromFlow(bodyResult, locals)
	if !reachable {
		return flowResult{state: state.clone()}
	}

	// A valid inclusive range always starts an iteration. Preserve the
	// existing conservative initialization rule for the main program.
	exitStates := bodyResult.breakStates
	if a.function == nil {
		exitStates = append(exitStates, state)
	}
	if bodyResult.continues {
		exitStates = append(exitStates, bodyResult.state)
	}
	if len(exitStates) == 0 {
		return flowResult{state: state}
	}
	return continuingFlow(mergeInitializationStates(exitStates))
}

func (a *semanticAnalyzer) analyzeWhile(
	statement *WhileStatement,
	state initializationState,
	reachable bool,
) flowResult {
	a.analyzeCondition(statement.Condition, "enquanto", state, reachable)

	bodyReachable := reachable
	if a.function != nil {
		if v, known := literalValue(statement.Condition); known && v.Type == TypeLogical && !v.Logical {
			bodyReachable = false
		}
	}
	a.symbols.beginScope()
	a.loopDepth++
	bodyResult := a.analyzeBlockStatements(statement.Body, state.clone(), bodyReachable)
	a.loopDepth--
	locals := a.symbols.endScope()
	bodyResult = removeSymbolsFromFlow(bodyResult, locals)
	if !reachable {
		return flowResult{state: state.clone()}
	}

	if a.function != nil && alwaysTrue(statement.Condition) {
		if len(bodyResult.breakStates) == 0 {
			return flowResult{state: state}
		}
		return continuingFlow(mergeInitializationStates(bodyResult.breakStates))
	}
	// A pre-test loop normally has a zero-iteration exit path. Break states are
	// consumed here and therefore never terminate an enclosing loop.
	exitStates := []initializationState{state.clone()}
	if bodyResult.continues {
		exitStates = append(exitStates, bodyResult.state)
	}
	exitStates = append(exitStates, bodyResult.breakStates...)
	return continuingFlow(mergeInitializationStates(exitStates))
}

func (a *semanticAnalyzer) analyzeRepeat(
	statement *RepeatStatement,
	state initializationState,
	reachable bool,
) flowResult {
	// Body declarations remain visible to the final condition, matching the
	// existing repeat scope. They are removed from every state at loop exit.
	a.symbols.beginScope()
	a.loopDepth++
	bodyResult := a.analyzeBlockStatements(statement.Body, state.clone(), reachable)
	a.loopDepth--

	if bodyResult.continues {
		a.analyzeCondition(statement.Condition, "enquanto final de 'repita'", bodyResult.state, true)
	} else {
		// The final condition is lexically present even when no path reaches it.
		// Check names and types without borrowing initialization from a pare exit.
		a.analyzeCondition(statement.Condition, "enquanto final de 'repita'", state.clone(), false)
	}

	locals := a.symbols.endScope()
	bodyResult = removeSymbolsFromFlow(bodyResult, locals)
	if !reachable {
		return flowResult{state: state.clone()}
	}
	exitStates := make([]initializationState, 0, 1+len(bodyResult.breakStates))
	if bodyResult.continues && !(a.function != nil && alwaysTrue(statement.Condition)) {
		// Without constant-condition evaluation, the normal path may leave the
		// loop after its mandatory first iteration.
		exitStates = append(exitStates, bodyResult.state)
	}
	exitStates = append(exitStates, bodyResult.breakStates...)
	if len(exitStates) == 0 {
		return flowResult{state: state.clone()}
	}
	return continuingFlow(mergeInitializationStates(exitStates))
}

func (a *semanticAnalyzer) analyzeBlock(
	block *Block,
	state initializationState,
	reachable bool,
) flowResult {
	a.symbols.beginScope()
	result := a.analyzeBlockStatements(block, state, reachable)
	locals := a.symbols.endScope()
	return removeSymbolsFromFlow(result, locals)
}

func (a *semanticAnalyzer) analyzeBlockStatements(
	block *Block,
	state initializationState,
	reachable bool,
) flowResult {
	if block == nil {
		if reachable {
			return continuingFlow(state)
		}
		return flowResult{state: state.clone()}
	}
	return a.analyzeStatements(block.Statements, state, reachable)
}

func removeSymbolsFromFlow(result flowResult, symbols []*Symbol) flowResult {
	result.state = result.state.without(symbols)
	for index := range result.breakStates {
		result.breakStates[index] = result.breakStates[index].without(symbols)
	}
	return result
}

func (a *semanticAnalyzer) analyzeCondition(
	expression Expression,
	command string,
	state initializationState,
	reachable bool,
) {
	a.analyzeExpectedType(
		expression,
		TypeLogical,
		fmt.Sprintf("A condição de %q", command),
		state,
		reachable,
	)
}

func (a *semanticAnalyzer) analyzeExpectedType(
	expression Expression,
	expected TypeName,
	subject string,
	state initializationState,
	reachable bool,
) {
	actual, _ := a.analyzeExpression(expression, state, reachable)
	if actual == unknownType || actual == expected {
		return
	}
	issue := a.addDiagnostic(
		fmt.Sprintf("%s precisa ser do tipo %s, mas recebeu %s.", subject, expected, actual),
		expression.NodePosition(),
	)
	a.addTypeHint(issue, expected, "")
}

// analyzeExpression returns type knowledge independently of semantic validity.
// A known type may accompany false (for example, an invalid typed symbol or a
// string containing an invalid reference). Consumers must preserve that false
// even when their own type checks succeed, and must not compare unknown types.
func (a *semanticAnalyzer) analyzeExpression(
	expression Expression,
	state initializationState,
	reachable bool,
) (TypeName, bool) {
	switch node := expression.(type) {
	case *IndexedExpression:
		return a.analyzeIndexed(node.Name, node.CanonicalName, node.Position, node.Indices, state, reachable)
	case *CallExpression:
		return a.analyzeCall(node, state, reachable, true)
	case *NumberLiteral:
		return TypeNumber, node != nil
	case *StringLiteral:
		if node == nil {
			return unknownType, false
		}
		return TypeText, a.analyzeStringLiteral(node, state, reachable)
	case *BooleanLiteral:
		return TypeLogical, node != nil
	case *IdentifierExpression:
		if node == nil {
			return unknownType, false
		}
		return a.analyzeIdentifier(node, state, reachable)
	case *GroupingExpression:
		if node == nil {
			return unknownType, false
		}
		return a.analyzeExpression(node.Expression, state, reachable)
	case *UnaryExpression:
		if node == nil {
			return unknownType, false
		}
		return a.analyzeUnary(node, state, reachable)
	case *BinaryExpression:
		if node == nil {
			return unknownType, false
		}
		return a.analyzeBinary(node, state, reachable)
	case nil:
		return unknownType, false
	default:
		position := expression.NodePosition()
		a.addDiagnostic("Esta expressão ainda não pode ser analisada semanticamente.", position)
		return unknownType, false
	}
}

func (a *semanticAnalyzer) analyzeStringLiteral(
	literal *StringLiteral,
	state initializationState,
	reachable bool,
) bool {
	valid := true
	for _, part := range literal.Parts {
		switch interpolation := part.(type) {
		case *StringTextPart:
			if interpolation == nil {
				valid = false
			}
		case *StringIdentifierPart:
			if interpolation == nil {
				valid = false
				continue
			}
			_, referenceValid := a.analyzeIdentifier(&IdentifierExpression{
				Name:          interpolation.Name,
				CanonicalName: interpolation.CanonicalName,
				Position:      interpolation.Position,
			}, state, reachable)
			valid = referenceValid && valid
		case *StringExpressionPart:
			if interpolation == nil || interpolation.Expression == nil {
				valid = false
				continue
			}
			_, expressionValid := a.analyzeExpression(interpolation.Expression, state, reachable)
			valid = expressionValid && valid
		default:
			if part != nil {
				a.addDiagnostic(
					"Esta parte do texto interpolado ainda não pode ser analisada semanticamente.",
					part.NodePosition(),
				)
			}
			valid = false
		}
	}
	return valid
}

func (a *semanticAnalyzer) analyzeIdentifier(
	identifier *IdentifierExpression,
	state initializationState,
	reachable bool,
) (TypeName, bool) {
	symbol, declared := a.symbols.resolve(identifier.Name, identifier.CanonicalName)
	if !declared {
		a.addUndeclaredVariable(identifier.Name, identifier.Position)
		return unknownType, false
	}
	if len(symbol.Dimensions) > 0 {
		a.addDiagnostic(fmt.Sprintf("Indique uma posição de %q para usar um de seus valores.", identifier.Name), identifier.Position)
		return unknownType, false
	}
	if symbol.Invalid {
		return symbol.Type, false
	}
	if reachable && !state.isInitialized(symbol) {
		issue := a.addDiagnostic(
			fmt.Sprintf("A variável %q ainda não foi inicializada.", identifier.Name),
			identifier.Position,
		)
		a.addUninitializedHint(issue, symbol)
		return symbol.Type, false
	}
	if symbol.Type == unknownType {
		return unknownType, false
	}
	return symbol.Type, true
}

func (a *semanticAnalyzer) analyzeUnary(
	expression *UnaryExpression,
	state initializationState,
	reachable bool,
) (TypeName, bool) {
	operandType, valid := a.analyzeExpression(expression.Operand, state, reachable)
	if operandType == unknownType {
		return unknownType, false
	}

	switch expression.Operator.Type {
	case TokenPlus, TokenMinus:
		if operandType != TypeNumber {
			a.addUnaryTypeDiagnostic(expression.Operator, TypeNumber, operandType)
			return unknownType, false
		}
		return TypeNumber, valid
	case TokenNao:
		if operandType != TypeLogical {
			a.addUnaryTypeDiagnostic(expression.Operator, TypeLogical, operandType)
			return unknownType, false
		}
		return TypeLogical, valid
	default:
		a.addDiagnostic(
			fmt.Sprintf("O operador %q não é um operador unário válido.", operatorName(expression.Operator)),
			positionOfOperator(expression.Operator, expression.Position),
		)
		return unknownType, false
	}
}

func (a *semanticAnalyzer) analyzeBinary(
	expression *BinaryExpression,
	state initializationState,
	reachable bool,
) (TypeName, bool) {
	leftType, leftValid := a.analyzeExpression(expression.Left, state, reachable)
	rightType, rightValid := a.analyzeExpression(expression.Right, state, reachable)
	if leftType == unknownType || rightType == unknownType {
		return unknownType, false
	}
	operandsValid := leftValid && rightValid

	switch expression.Operator.Type {
	case TokenPlus, TokenMinus, TokenStar, TokenSlash:
		return a.analyzeBinaryOperands(expression, leftType, rightType, TypeNumber, TypeNumber, operandsValid)
	case TokenE, TokenOu:
		return a.analyzeBinaryOperands(expression, leftType, rightType, TypeLogical, TypeLogical, operandsValid)
	case TokenGreater, TokenLess, TokenGreaterEqual, TokenLessEqual:
		return a.analyzeBinaryOperands(expression, leftType, rightType, TypeNumber, TypeLogical, operandsValid)
	case TokenEqualEqual, TokenNotEqual:
		if leftType != rightType {
			issue := a.addDiagnostic(
				fmt.Sprintf(
					"O operador %q só pode comparar valores do mesmo tipo, mas recebeu %s e %s.",
					operatorName(expression.Operator),
					leftType,
					rightType,
				),
				positionOfOperator(expression.Operator, expression.Position),
			)
			a.addTypeHint(issue, leftType, operatorName(expression.Operator))
			return unknownType, false
		}
		return TypeLogical, operandsValid
	default:
		a.addDiagnostic(
			fmt.Sprintf("O operador %q não é um operador binário válido.", operatorName(expression.Operator)),
			positionOfOperator(expression.Operator, expression.Position),
		)
		return unknownType, false
	}
}

func (a *semanticAnalyzer) analyzeBinaryOperands(
	expression *BinaryExpression,
	leftType, rightType, expectedType, resultType TypeName,
	operandsValid bool,
) (TypeName, bool) {
	if leftType != expectedType || rightType != expectedType {
		issue := a.addDiagnostic(
			fmt.Sprintf(
				"O operador %q precisa de operandos do tipo %s, mas recebeu %s e %s.",
				operatorName(expression.Operator),
				expectedType,
				leftType,
				rightType,
			),
			positionOfOperator(expression.Operator, expression.Position),
		)
		a.addTypeHint(issue, expectedType, operatorName(expression.Operator))
		return unknownType, false
	}
	return resultType, operandsValid
}

func (a *semanticAnalyzer) addUnaryTypeDiagnostic(operator Token, expected, actual TypeName) {
	issue := a.addDiagnostic(
		fmt.Sprintf(
			"O operador %q precisa de um operando do tipo %s, mas recebeu %s.",
			operatorName(operator),
			expected,
			actual,
		),
		positionOfOperator(operator, SourcePosition{Line: operator.Line, Column: operator.Column}),
	)
	a.addTypeHint(issue, expected, "")
}

func (a *semanticAnalyzer) addTypeMismatch(name string, expected, actual TypeName, position SourcePosition) {
	issue := a.addDiagnostic(
		fmt.Sprintf(
			"A variável %q é do tipo %s, mas recebeu um valor do tipo %s.",
			name,
			expected,
			actual,
		),
		position,
	)
	a.addTypeHint(issue, expected, "")
}

func (a *semanticAnalyzer) addRedeclarationDiagnostic(name string, position SourcePosition, hint DiagnosticHint) {
	issue := a.addDiagnostic(
		fmt.Sprintf("A variável %q já foi declarada em um escopo visível.", name),
		position,
	)
	a.hints.record(issue, hint)
}

func readTargetPosition(statement *ReadStatement) SourcePosition {
	if statement.NamePosition.Line > 0 && statement.NamePosition.Column > 0 {
		return statement.NamePosition
	}
	return statement.Position
}

func (a *semanticAnalyzer) addUndeclaredVariable(name string, position SourcePosition) {
	issue := a.addDiagnostic(fmt.Sprintf("A variável %q não foi declarada.", name), position)
	if a.hints != nil {
		a.hints[issue] = DiagnosticHint{
			Code:    "undeclared_variable",
			Message: "Confira se escreveu o nome da mesma forma em todas as linhas. Se for uma variável nova, crie-a antes de usá-la. O exemplo começa com zero.",
			Example: fmt.Sprintf("var %s = 0", name),
		}
	}
}

func (a *semanticAnalyzer) addUninitializedHint(issue Diagnostic, symbol *Symbol) {
	if a.hints == nil {
		return
	}
	value := "0"
	switch symbol.Type {
	case TypeText:
		value = `"Olá"`
	case TypeLogical:
		value = "falso"
	}
	a.hints[issue] = DiagnosticHint{
		Code:    "uninitialized_variable",
		Message: "Dê um valor à variável antes de usá-la. Se isso acontece dentro de se, confira se ela recebe um valor em qualquer resultado da condição.",
		Example: symbol.Name + " = " + value,
	}
}

func (a *semanticAnalyzer) addTypeHint(issue Diagnostic, expected TypeName, binaryOperator string) {
	if a.hints == nil {
		return
	}
	var guidance, first, second string
	switch expected {
	case TypeNumber:
		guidance = "Use valores numéricos aqui. Escreva números sem aspas."
		first, second = "10", "2"
	case TypeText:
		guidance = "Use texto aqui. Escreva as palavras entre aspas duplas."
		first, second = `"Ana"`, `"Bia"`
	case TypeLogical:
		guidance = "Use um valor lógico aqui, como verdadeiro, falso ou uma comparação."
		first, second = "verdadeiro", "falso"
	default:
		return
	}
	if binaryOperator != "" {
		first += " " + binaryOperator + " " + second
	}
	a.hints[issue] = DiagnosticHint{Code: "incompatible_types", Message: guidance, Example: first}
}

func (a *semanticAnalyzer) addDiagnostic(message string, position SourcePosition) Diagnostic {
	issue := Diagnostic{
		Message: message,
		Line:    position.Line,
		Column:  position.Column,
	}
	a.diagnostics = append(a.diagnostics, issue)
	return issue
}

func operatorName(operator Token) string {
	if operator.Lexeme != "" {
		return operator.Lexeme
	}
	return string(operator.Type)
}

func positionOfOperator(operator Token, fallback SourcePosition) SourcePosition {
	if operator.Line > 0 && operator.Column > 0 {
		return SourcePosition{Line: operator.Line, Column: operator.Column}
	}
	return fallback
}
