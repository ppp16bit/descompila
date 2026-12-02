package language

func identifierFromToken(token Token) IdentifierExpression {
	return IdentifierExpression{Name: token.Lexeme, CanonicalName: token.Canonical, Position: positionOf(token)}
}

func (p *Parser) parseIndices() []Expression {
	var indices []Expression
	for p.match(TokenLeftBracket) {
		indices = append(indices, p.parseExpression())
		p.consume(TokenRightBracket, "']' após a posição", DiagnosticHint{})
	}
	return indices
}

func (p *Parser) parseCall(name Token) *CallExpression {
	call := &CallExpression{IdentifierExpression: identifierFromToken(name)}
	p.advance() // opening parenthesis
	if !p.check(TokenRightParen) {
		call.Arguments = p.parseExpressionList()
	}
	p.consume(TokenRightParen, "')' após os argumentos", hintParentheses)
	return call
}

func (p *Parser) parseExpressionList() []Expression {
	values := []Expression{p.parseExpression()}
	for p.match(TokenComma) {
		values = append(values, p.parseExpression())
	}
	return values
}

func (p *Parser) parseCollectionInitializer() *CollectionInitializer {
	init := &CollectionInitializer{Position: positionOf(p.advance())}
	if p.check(TokenLeftBrace) {
		init.Matrix = true
		for {
			if _, ok := p.consume(TokenLeftBrace, "'{' para iniciar a linha da matriz", DiagnosticHint{}); !ok {
				break
			}
			init.Rows = append(init.Rows, p.parseElements())
			p.consume(TokenRightBrace, "'}' para fechar a linha", DiagnosticHint{})
			if !p.match(TokenComma) {
				break
			}
		}
	} else {
		init.Rows = [][]Expression{p.parseElements()}
	}
	p.consume(TokenRightBrace, "'}' para fechar a coleção", DiagnosticHint{})
	return init
}

func (p *Parser) parseElements() []Expression {
	if p.check(TokenRightBrace) {
		return nil
	}
	return p.parseExpressionList()
}

func (p *Parser) parseFunction() Statement {
	s := &FunctionStatement{Position: positionOf(p.advance())}
	name, _ := p.consume(TokenIdentifier, "um nome para a função", DiagnosticHint{})
	s.Name, s.CanonicalName = name.Lexeme, name.Canonical
	p.consume(TokenLeftParen, "'(' antes dos parâmetros", hintParentheses)
	if !p.check(TokenRightParen) {
		for {
			kind := p.parseTypeAnnotation("no início do parâmetro")
			p.consume(TokenColon, "':' entre o tipo e o nome do parâmetro", DiagnosticHint{})
			param, ok := p.consume(TokenIdentifier, "um nome de parâmetro", DiagnosticHint{})
			if ok && kind != nil {
				s.Parameters = append(s.Parameters, Parameter{IdentifierExpression: identifierFromToken(param), Type: kind.Name})
			}
			if !p.match(TokenComma) {
				break
			}
		}
	}
	p.consume(TokenRightParen, "')' após os parâmetros", hintParentheses)
	if p.match(TokenComo) {
		s.Result = p.parseTypeAnnotation("após 'como'")
	}
	s.Body = p.parseBlock()
	return s
}

func (p *Parser) parseChoice() Statement {
	s := &ChoiceStatement{Position: positionOf(p.advance())}
	s.Selector = p.parseRequiredExpression("um valor após 'escolha'", hintCondition)
	if !p.beginBlock(&Block{}) {
		return s
	}
	if !p.check(TokenCaso) {
		p.addExpectedDiagnostic("um 'caso' na escolha", p.peek(), DiagnosticHint{})
	}
	for p.match(TokenCaso) {
		pos := positionOf(p.previous())
		literal := p.parseCaseLiteral()
		s.Cases = append(s.Cases, ChoiceCase{Literal: literal, Position: pos, Body: p.parseBlock()})
	}
	if p.match(TokenOutro) {
		s.OtherwisePosition = positionOf(p.previous())
		s.Otherwise = p.parseBlock()
	}
	p.consume(TokenDedent, "o fim da escolha ('outro' deve ser o último bloco)", hintIndentation)
	return s
}

func (p *Parser) parseCaseLiteral() Expression {
	switch p.peek().Type {
	case TokenNumber, TokenString, TokenVerdadeiro, TokenFalso:
		return p.parsePrimary()
	case TokenPlus, TokenMinus:
		sign := p.advance()
		if p.check(TokenNumber) {
			return &UnaryExpression{Operator: sign, Operand: p.parsePrimary(), Position: positionOf(sign)}
		}
	}
	p.addExpectedDiagnostic("um número, texto entre aspas ou valor lógico após 'caso'", p.peek(), DiagnosticHint{})
	p.synchronizeBlockHeader()
	return nil
}
