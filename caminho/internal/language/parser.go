package language

import (
	"fmt"
	"slices"
)

// Parser consumes lexer tokens with one-token predictive decisions. Each
// grammar precedence level has a corresponding function; repeated grammar
// tails are loops so long left-associative sequences do not grow the stack.
type Parser struct {
	tokens             []Token
	current            int
	diagnostics        []Diagnostic
	hints              diagnosticHints
	missingBlockColons map[int]struct{}
}

// NewParser creates a parser at the first token. A private copy is completed
// with EOF when a caller supplies an empty or incomplete token stream.
func NewParser(tokens []Token) *Parser {
	if len(tokens) == 0 || tokens[len(tokens)-1].Type != TokenEOF {
		completed := append([]Token(nil), tokens...)
		eof := Token{Type: TokenEOF, Line: 1, Column: 1}
		if len(tokens) > 0 {
			eof.Line = tokens[len(tokens)-1].Line
			eof.Column = tokens[len(tokens)-1].Column
		}
		tokens = append(completed, eof)
	}

	return &Parser{tokens: tokens}
}

// Parse builds a Program from a token stream. When diagnostics are returned,
// the program is explicitly marked invalid even if recovery retained nodes.
// Callers that supply tokens directly must ensure their complete lexemes were
// already validated lexically and must retain those lexical diagnostics. This
// is especially important for STRING: interpolation parsing does not repeat an
// invalid UTF-8 diagnostic already owned by the lexer of the outer token.
func Parse(tokens []Token) (*Program, []Diagnostic) {
	return NewParser(tokens).ParseProgram()
}

// ParseProgram implements Programa -> Lista EOF.
func (p *Parser) ParseProgram() (*Program, []Diagnostic) {
	start := positionOf(p.peek())
	statements := p.parseStatementList(TokenEOF)

	if !p.check(TokenEOF) {
		p.addExpectedDiagnostic("o fim do programa", p.peek(), hintCommandEnd)
	}
	if len(statements) > 0 {
		start = statements[0].NodePosition()
	}

	program := &Program{
		Statements: statements,
		Position:   start,
		Valid:      len(p.diagnostics) == 0,
	}
	return program, p.diagnostics
}

// parseStatementList implements the iterative form of
// Lista -> Comando Lista | epsilon. stop belongs to the caller and is never
// consumed here.
func (p *Parser) parseStatementList(stop TokenType) []Statement {
	var statements []Statement

	for !p.check(stop) && !p.isAtEnd() {
		if !isCommandStart(p.peek().Type) {
			unexpected := p.peek()
			if unexpected.Type == TokenIndent {
				p.addDiagnostic("A indentação não era esperada neste ponto.", unexpected, hintUnexpectedIndent)
				p.recoverUnexpectedIndent()
				continue
			}
			if unexpected.Type == TokenDedent {
				// A DEDENT closes the caller's block. At top level it has no owner,
				// so consuming it is the only way to guarantee progress.
				if stop == TokenDedent {
					break
				}
				p.addDiagnostic("O fim de um bloco não era esperado neste ponto.", unexpected, hintIndentation)
				p.advance()
				continue
			}

			hint := hintCommandStart
			switch unexpected.Type {
			case TokenSenao:
				hint = hintElse
			case TokenNewline:
				// The lexer can leave a line break after rejecting all code on a line.
				hint = DiagnosticHint{}
			}
			p.addDiagnostic(
				fmt.Sprintf("O trecho %s não era esperado no início desta linha.", describeToken(unexpected)),
				unexpected,
				hint,
			)
			p.synchronizeLine()
			continue
		}

		before := p.current
		statement := p.parseCommand()
		if statement != nil {
			statements = append(statements, statement)
		}
		if p.current == before {
			// Defensive progress guarantee for recovery paths.
			p.synchronizeLine()
			if p.current == before && !p.check(stop) && !p.isAtEnd() {
				p.advance()
			}
		}
	}

	return statements
}

// parseCommand implements the LL(1) selection for Comando. Simple commands
// own their trailing NEWLINE; compound commands consume all delimiters in
// their productions.
func (p *Parser) parseCommand() Statement {
	switch p.peek().Type {
	case TokenVar, TokenIdentifier, TokenLeia, TokenEscreva, TokenPare, TokenRetorne:
		diagnosticsBefore := len(p.diagnostics)
		statement := p.parseSimple()
		p.finishSimpleCommand(diagnosticsBefore)
		return statement
	case TokenEscolha:
		return p.parseChoice()
	case TokenFuncao:
		return p.parseFunction()
	case TokenSe:
		return p.parseDecision()
	case TokenPara:
		return p.parseFor()
	case TokenEnquanto:
		return p.parseWhile()
	case TokenRepita:
		return p.parseRepeat()
	default:
		return nil
	}
}

func (p *Parser) parseSimple() Statement {
	switch p.peek().Type {
	case TokenVar:
		return p.parseVariableDeclaration()
	case TokenIdentifier:
		return p.parseAssignment()
	case TokenLeia:
		return p.parseRead()
	case TokenEscreva:
		return p.parseShow()
	case TokenRetorne:
		s := &ReturnStatement{Position: positionOf(p.advance())}
		if !p.isLineBoundary() {
			s.Value = p.parseExpression()
		}
		return s
	case TokenPare:
		keyword := p.advance()
		return &BreakStatement{Position: positionOf(keyword)}
	default:
		return nil
	}
}

func (p *Parser) parseVariableDeclaration() Statement {
	keyword := p.advance()
	name, ok := p.consume(TokenIdentifier, "um nome de variável após 'var'", hintVariableName)
	if !ok {
		p.synchronizeLineWithoutConsumingBoundary()
		return nil
	}

	declaration := &VariableDeclaration{
		Name:          name.Lexeme,
		CanonicalName: name.Canonical,
		Position:      positionOf(keyword),
	}

	declaration.Dimensions = p.parseIndices()
	if p.match(TokenColon) {
		declaration.Type = p.parseTypeAnnotation("após ':'")
	}
	if p.match(TokenAssign) {
		assignment := p.previous()
		if p.check(TokenLeftBrace) {
			declaration.Elements = p.parseCollectionInitializer()
			return declaration
		}
		if !isExpressionStart(p.peek().Type) {
			p.addDiagnostic("Era esperada uma expressão após '='.", assignment, hintAssignmentValue)
			if !p.isLineBoundary() {
				p.synchronizeLineWithoutConsumingBoundary()
			}
			return declaration
		}
		declaration.Initializer = p.parseExpression()
	}

	return declaration
}

func (p *Parser) parseTypeAnnotation(context string) *TypeAnnotation {
	token := p.peek()
	var name TypeName

	switch token.Type {
	case TokenNumero:
		name = TypeNumber
	case TokenTexto:
		name = TypeText
	case TokenLogico:
		name = TypeLogical
	default:
		p.addDiagnostic(
			"Era esperado um tipo válido "+context+". Use 'numero', 'texto' ou 'logico'.",
			token,
			hintTypeName,
		)
		if !p.isLineBoundary() && !p.check(TokenAssign) {
			p.advance()
		}
		return nil
	}

	p.advance()
	return &TypeAnnotation{Name: name, Position: positionOf(token)}
}

func (p *Parser) parseAssignment() Statement {
	name := p.advance()
	if p.check(TokenLeftParen) {
		return &CallStatement{Call: p.parseCall(name)}
	}
	assignment := &Assignment{
		Indices:       p.parseIndices(),
		Name:          name.Lexeme,
		CanonicalName: name.Canonical,
		Position:      positionOf(name),
	}

	operator, ok := p.consume(TokenAssign, "'=' após o nome da variável", hintAssignmentEquals)
	if !ok {
		p.synchronizeLineWithoutConsumingBoundary()
		return assignment
	}
	if !isExpressionStart(p.peek().Type) {
		p.addDiagnostic("Era esperada uma expressão após '='.", operator, hintAssignmentValue)
		if !p.isLineBoundary() {
			p.synchronizeLineWithoutConsumingBoundary()
		}
		return assignment
	}

	assignment.Value = p.parseExpression()
	return assignment
}

func (p *Parser) parseRead() Statement {
	keyword := p.advance()
	statement := &ReadStatement{Position: positionOf(keyword)}
	name, ok := p.consume(TokenIdentifier, "um nome de variável após 'leia'", hintReadTarget)
	if !ok {
		p.synchronizeLineWithoutConsumingBoundary()
		return statement
	}
	statement.Name = name.Lexeme
	statement.CanonicalName = name.Canonical
	statement.NamePosition = positionOf(name)
	statement.Indices = p.parseIndices()
	return statement
}

func (p *Parser) parseShow() Statement {
	keyword := p.advance()
	statement := &ShowStatement{Position: positionOf(keyword)}
	if !isExpressionStart(p.peek().Type) {
		p.addDiagnostic("O comando 'escreva' precisa de uma expressão.", keyword, hintShowValue)
		if !p.isLineBoundary() {
			p.synchronizeLineWithoutConsumingBoundary()
		}
		return statement
	}
	statement.Expression = p.parseExpression()
	for p.match(TokenComma) {
		statement.Additional = append(statement.Additional, p.parseExpression())
	}
	return statement
}

func (p *Parser) parseDecision() Statement {
	keyword := p.advance()
	statement := &IfStatement{Position: positionOf(keyword)}
	statement.Condition = p.parseRequiredExpression("uma condição após 'se'", hintCondition)
	statement.Then = p.parseBlock()

	for p.match(TokenSenao) {
		senao := p.previous()
		if p.match(TokenSe) {
			clause := &ElseIfClause{Position: positionOf(senao)}
			clause.Condition = p.parseRequiredExpression("uma condição após 'senao se'", hintCondition)
			clause.Body = p.parseBlock()
			statement.ElseIfs = append(statement.ElseIfs, clause)
			continue
		}

		statement.ElsePosition = positionOf(senao)
		statement.Else = p.parseBlock()
		break
	}

	return statement
}

func (p *Parser) parseFor() Statement {
	keyword := p.advance()
	statement := &ForStatement{Position: positionOf(keyword)}

	iterator, ok := p.consume(TokenIdentifier, "um nome para o contador após 'para'", hintForIterator)
	if ok {
		statement.Iterator = iterator.Lexeme
		statement.IteratorCanonical = iterator.Canonical
	} else if p.isBlockStartOrBoundary() {
		statement.Body = p.parseBlock()
		return statement
	}
	if _, ok = p.consume(TokenEm, "'em' após o contador do 'para'", hintForRange); !ok && p.isBlockStartOrBoundary() {
		statement.Body = p.parseBlock()
		return statement
	}
	statement.Start = p.parseRequiredExpression("o início do intervalo", hintForRange)
	if statement.Start == nil && p.isBlockStartOrBoundary() {
		statement.Body = p.parseBlock()
		return statement
	}
	if _, ok = p.consume(TokenRange, "'..' entre o início e o fim do intervalo", hintForRange); !ok && p.isBlockStartOrBoundary() {
		statement.Body = p.parseBlock()
		return statement
	}
	statement.End = p.parseRequiredExpression("o fim do intervalo", hintForRange)
	statement.Body = p.parseBlock()
	return statement
}

func (p *Parser) parseWhile() Statement {
	keyword := p.advance()
	statement := &WhileStatement{Position: positionOf(keyword)}
	statement.Condition = p.parseRequiredExpression("uma condição após 'enquanto'", hintCondition)
	statement.Body = p.parseBlock()
	return statement
}

func (p *Parser) parseRepeat() Statement {
	keyword := p.advance()
	statement := &RepeatStatement{Position: positionOf(keyword)}
	statement.Body = p.parseBlock()

	_, ok := p.consume(TokenEnquanto, "'enquanto' após o bloco de 'repita'", hintRepeatCondition)
	if !ok {
		return statement
	}
	diagnosticsBefore := len(p.diagnostics)
	statement.Condition = p.parseRequiredExpression("uma condição após 'enquanto'", hintRepeatCondition)
	p.finishSimpleCommand(diagnosticsBefore)
	return statement
}

// parseBlock implements Bloco -> COLON NEWLINE INDENT Comando Lista DEDENT.
// Missing header delimiters are treated as insertions when the next structural
// token makes that recovery unambiguous. A DEDENT is consumed only here, by
// the block that owns it.
func (p *Parser) parseBlock() *Block {
	block := &Block{Position: positionOf(p.peek())}
	if !p.beginBlock(block) {
		return block
	}
	block.Statements = p.parseStatementList(TokenDedent)
	p.consume(TokenDedent, "o fim do bloco indentado", hintIndentation)
	return block
}

func (p *Parser) beginBlock(block *Block) bool {
	if p.check(TokenNewline) {
		// A missing delimiter alone does not damage the expression before it.
		if p.missingBlockColons == nil {
			p.missingBlockColons = make(map[int]struct{})
		}
		p.missingBlockColons[len(p.diagnostics)] = struct{}{}
	}

	if colon, ok := p.consume(TokenColon, "':' antes do bloco", hintBlockColon); ok {
		block.Position = positionOf(colon)
	} else {
		p.synchronizeBlockHeader()
		if p.match(TokenColon) {
			block.Position = positionOf(p.previous())
		}
	}

	if !p.match(TokenNewline) {
		p.addExpectedDiagnostic("o fim da linha antes do bloco", p.peek(), hintIndentedBlock)
		p.synchronizeBlockHeader()
		p.match(TokenNewline)
	}

	if !p.match(TokenIndent) {
		p.addExpectedDiagnostic("um bloco indentado com pelo menos um comando", p.peek(), hintIndentedBlock)
		return false
	}
	indent := p.previous()
	block.Position = positionOf(indent)

	if p.check(TokenDedent) || p.isAtEnd() {
		p.addExpectedDiagnostic("um comando dentro do bloco", p.peek(), hintIndentedBlock)
	}
	return true
}

func (p *Parser) parseRequiredExpression(expected string, hint DiagnosticHint) Expression {
	if !isExpressionStart(p.peek().Type) {
		p.addExpectedDiagnostic(expected, p.peek(), hint)
		return nil
	}
	return p.parseExpression()
}

// Expression levels propagate missing operands as nil before consuming another
// operator or building a node. This entry point recovers the failed expression
// up to a delimiter owned by its caller. A non-nil result still requires the
// caller to check its closing delimiter; operator tails delegate FOLLOW checks
// to enclosing levels and ultimately to that caller (see docs/parser-ll1.md).
func (p *Parser) parseExpression() Expression {
	expression := p.parseOr()
	if expression == nil {
		p.synchronizeExpression()
	}
	return expression
}

func (p *Parser) parseOr() Expression {
	left := p.parseAnd()
	if left == nil {
		return nil
	}
	for p.match(TokenOu) {
		operator := p.previous()
		right := p.parseBinaryOperand(operator, p.parseAnd)
		if right == nil {
			return nil
		}
		left = newBinary(left, operator, right)
	}
	return left
}

func (p *Parser) parseAnd() Expression {
	left := p.parseComparison()
	if left == nil {
		return nil
	}
	for p.match(TokenE) {
		operator := p.previous()
		right := p.parseBinaryOperand(operator, p.parseComparison)
		if right == nil {
			return nil
		}
		left = newBinary(left, operator, right)
	}
	return left
}

func (p *Parser) parseComparison() Expression {
	left := p.parseSum()
	if left == nil {
		return nil
	}
	if !isComparator(p.peek().Type) {
		return left
	}

	operator := p.advance()
	right := p.parseBinaryOperand(operator, p.parseSum)
	if right == nil {
		return nil
	}
	comparison := newBinary(left, operator, right)

	if isComparator(p.peek().Type) {
		p.addDiagnostic(
			"Comparações encadeadas não são permitidas. Escreva duas comparações completas ligadas por 'e', como: 1 < idade e idade < 18.",
			p.peek(),
			hintChainedComparison,
		)
		// Consume further comparison tails to prevent a second, less useful
		// command-boundary diagnostic while keeping the first comparison tree.
		for isComparator(p.peek().Type) {
			extra := p.advance()
			if p.parseBinaryOperand(extra, p.parseSum) == nil {
				return nil
			}
		}
	}

	return comparison
}

func (p *Parser) parseSum() Expression {
	left := p.parseProduct()
	if left == nil {
		return nil
	}
	for p.check(TokenPlus) || p.check(TokenMinus) {
		operator := p.advance()
		right := p.parseBinaryOperand(operator, p.parseProduct)
		if right == nil {
			return nil
		}
		left = newBinary(left, operator, right)
	}
	return left
}

func (p *Parser) parseProduct() Expression {
	left := p.parseUnary()
	if left == nil {
		return nil
	}
	for p.check(TokenStar) || p.check(TokenSlash) {
		operator := p.advance()
		right := p.parseBinaryOperand(operator, p.parseUnary)
		if right == nil {
			return nil
		}
		left = newBinary(left, operator, right)
	}
	return left
}

func (p *Parser) parseUnary() Expression {
	if p.match(TokenNao, TokenPlus, TokenMinus) {
		operator := p.previous()
		if !isExpressionStart(p.peek().Type) {
			p.addDiagnostic(fmt.Sprintf("O operador %q precisa de um operando.", operator.Lexeme), operator, hintUnaryOperand)
			return nil
		}
		operand := p.parseUnary()
		if operand == nil {
			return nil
		}
		return &UnaryExpression{
			Operator: operator,
			Operand:  operand,
			Position: positionOf(operator),
		}
	}
	return p.parsePrimary()
}

func (p *Parser) parsePrimary() Expression {
	if p.match(TokenNumber) {
		token := p.previous()
		return &NumberLiteral{Raw: token.Lexeme, Position: positionOf(token)}
	}
	if p.match(TokenString) {
		token := p.previous()
		return p.parseStringLiteral(token)
	}
	if p.match(TokenVerdadeiro, TokenFalso) {
		token := p.previous()
		return &BooleanLiteral{Value: token.Type == TokenVerdadeiro, Position: positionOf(token)}
	}
	if p.match(TokenIdentifier) {
		token := p.previous()
		if p.check(TokenLeftParen) {
			return p.parseCall(token)
		}
		name := identifierFromToken(token)
		if p.check(TokenLeftBracket) {
			return &IndexedExpression{IdentifierExpression: name, Indices: p.parseIndices()}
		}
		return &name
	}
	if p.match(TokenLeftParen) {
		opening := p.previous()
		if p.check(TokenRightParen) {
			p.addDiagnostic("A expressão entre parênteses está incompleta.", p.peek(), hintParentheses)
			p.advance()
			return nil
		}
		expression := p.parseExpression()
		if expression == nil {
			// The inner expression has already diagnosed and synchronized the
			// failure. Only this grouping owns its closing parenthesis.
			p.match(TokenRightParen)
			return nil
		}
		if !p.match(TokenRightParen) {
			p.addExpectedDiagnostic("')' para fechar a expressão", p.peek(), hintParentheses)
			p.synchronizeExpression()
			p.match(TokenRightParen)
			return nil
		}
		return &GroupingExpression{Expression: expression, Position: positionOf(opening)}
	}

	unexpected := p.peek()
	if isBinaryOperator(unexpected.Type) {
		p.addDiagnostic(
			fmt.Sprintf("O operador %q precisa de um operando à esquerda.", unexpected.Lexeme),
			unexpected,
			hintBinaryOperand,
		)
		p.advance()
		return nil
	}
	p.addDiagnostic(
		fmt.Sprintf("O trecho %s não era esperado neste cálculo.", describeToken(unexpected)),
		unexpected,
		hintUnexpectedExpression,
	)
	if !p.isExpressionBoundary() {
		p.advance()
	}
	return nil
}

func (p *Parser) parseBinaryOperand(operator Token, parse func() Expression) Expression {
	if !isExpressionStart(p.peek().Type) {
		p.addDiagnostic(
			fmt.Sprintf("O operador %q precisa de um operando à direita.", operator.Lexeme),
			operator,
			hintBinaryOperand,
		)
		return nil
	}
	return parse()
}

func newBinary(left Expression, operator Token, right Expression) Expression {
	return &BinaryExpression{
		Left:     left,
		Operator: operator,
		Right:    right,
		Position: left.NodePosition(),
	}
}

// finishSimpleCommand enforces the explicit NEWLINE in Simples NEWLINE and in
// the final line of repita. Once the command has diagnosed an error, discard
// its remainder without a duplicate boundary diagnostic. Recovery never
// consumes a DEDENT or EOF.
func (p *Parser) finishSimpleCommand(diagnosticsBefore int) {
	if len(p.diagnostics) > diagnosticsBefore {
		p.synchronizeLine()
		return
	}
	if p.match(TokenNewline) {
		return
	}

	unexpected := p.peek()
	if p.check(TokenDedent) || p.isAtEnd() {
		p.addExpectedDiagnostic("o fim da linha após o comando", unexpected, hintCommandEnd)
		return
	}
	p.addDiagnostic(
		fmt.Sprintf("O trecho %s não era esperado após o comando.", describeToken(unexpected)),
		unexpected,
		hintCommandEnd,
	)
	p.synchronizeLine()
}

// synchronizeLine discards one invalid command remainder and consumes its
// NEWLINE, while preserving DEDENT and EOF for their owners.
func (p *Parser) synchronizeLine() {
	p.synchronizeLineWithoutConsumingBoundary()
	p.match(TokenNewline)
}

func (p *Parser) synchronizeLineWithoutConsumingBoundary() {
	for !p.isAtEnd() && !p.check(TokenNewline) && !p.check(TokenDedent) {
		p.advance()
	}
}

// synchronizeExpression skips the damaged remainder without consuming the
// caller's delimiters. Parentheses opened while skipping are balanced locally;
// line and block boundaries always stop recovery, even if parentheses remain
// unmatched. Each iteration consumes a token or returns.
func (p *Parser) synchronizeExpression() {
	depth := 0
	for !p.isLineBoundary() && !p.check(TokenIndent) {
		if depth == 0 && p.isExpressionBoundary() {
			return
		}
		switch p.advance().Type {
		case TokenLeftParen:
			depth++
		case TokenRightParen:
			depth--
		}
	}
}

// recoverUnexpectedIndent consumes exactly the indentation region that caused
// the diagnostic. The matching DEDENT belongs to that unexpected INDENT, not
// to the caller's block.
func (p *Parser) recoverUnexpectedIndent() {
	p.advance() // INDENT
	p.parseStatementList(TokenDedent)
	if !p.match(TokenDedent) {
		p.addExpectedDiagnostic("o fim da indentação inesperada", p.peek(), hintIndentation)
	}
}

func (p *Parser) synchronizeBlockHeader() {
	for !p.isAtEnd() &&
		!p.check(TokenColon) &&
		!p.check(TokenNewline) &&
		!p.check(TokenIndent) &&
		!p.check(TokenDedent) {
		p.advance()
	}
}

func (p *Parser) consume(tokenType TokenType, expected string, hint DiagnosticHint) (Token, bool) {
	if p.check(tokenType) {
		return p.advance(), true
	}
	p.addExpectedDiagnostic(expected, p.peek(), hint)
	return Token{}, false
}

func (p *Parser) addExpectedDiagnostic(expected string, found Token, hint DiagnosticHint) {
	p.addDiagnostic(
		fmt.Sprintf("Era esperado %s, mas foi encontrado %s.", expected, describeToken(found)),
		found,
		hint,
	)
}

func (p *Parser) isLineBoundary() bool {
	return p.check(TokenNewline) || p.check(TokenDedent) || p.isAtEnd()
}

func (p *Parser) isBlockStartOrBoundary() bool {
	return p.check(TokenColon) || p.check(TokenIndent) || p.isLineBoundary()
}

func (p *Parser) isExpressionBoundary() bool {
	switch p.peek().Type {
	case TokenNewline, TokenDedent, TokenEOF, TokenRightParen, TokenRightBracket, TokenRightBrace, TokenComma, TokenColon, TokenRange:
		return true
	default:
		return false
	}
}

func (p *Parser) match(types ...TokenType) bool {
	if slices.ContainsFunc(types, p.check) {
		p.advance()
		return true
	}
	return false
}

func (p *Parser) check(tokenType TokenType) bool { return p.peek().Type == tokenType }

func (p *Parser) advance() Token {
	if !p.isAtEnd() {
		p.current++
	}
	return p.previous()
}

func (p *Parser) isAtEnd() bool { return p.peek().Type == TokenEOF }

func (p *Parser) peek() Token { return p.tokens[p.current] }

func (p *Parser) previous() Token {
	if p.current == 0 {
		return p.tokens[0]
	}
	return p.tokens[p.current-1]
}

func (p *Parser) addDiagnostic(message string, token Token, hint DiagnosticHint) {
	issue := Diagnostic{Message: message, Line: token.Line, Column: token.Column}
	p.diagnostics = append(p.diagnostics, issue)
	p.hints.record(issue, hint)
}

func positionOf(token Token) SourcePosition {
	return SourcePosition{Line: token.Line, Column: token.Column}
}

func isCommandStart(tokenType TokenType) bool {
	switch tokenType {
	case TokenVar, TokenIdentifier, TokenLeia, TokenEscreva, TokenPare,
		TokenSe, TokenPara, TokenEnquanto, TokenRepita, TokenEscolha, TokenFuncao, TokenRetorne:
		return true
	default:
		return false
	}
}

func isExpressionStart(tokenType TokenType) bool {
	switch tokenType {
	case TokenNao, TokenPlus, TokenMinus, TokenNumber, TokenString,
		TokenVerdadeiro, TokenFalso, TokenIdentifier, TokenLeftParen:
		return true
	default:
		return false
	}
}

func isComparator(tokenType TokenType) bool {
	switch tokenType {
	case TokenGreater, TokenLess, TokenGreaterEqual, TokenLessEqual,
		TokenEqualEqual, TokenNotEqual:
		return true
	default:
		return false
	}
}

func isBinaryOperator(tokenType TokenType) bool {
	return isComparator(tokenType) || tokenType == TokenStar || tokenType == TokenSlash ||
		tokenType == TokenE || tokenType == TokenOu
}

func describeToken(token Token) string {
	if token.Lexeme != "" {
		return fmt.Sprintf("%q", token.Lexeme)
	}

	switch token.Type {
	case TokenEOF:
		return "de fim do arquivo"
	case TokenNewline:
		return "de fim da linha"
	case TokenIndent:
		return "de início de bloco"
	case TokenDedent:
		return "de fim de bloco"
	default:
		return fmt.Sprintf("do tipo %s", token.Type)
	}
}
