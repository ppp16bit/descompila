package language

import (
	"fmt"
	"unicode/utf8"
)

// parseStringLiteral keeps the lexer contract of one STRING token and builds
// the interpolation structure inside that token. Embedded expressions are
// tokenized with Lex and parsed by Parser.parseExpression, so their syntax,
// precedence, associativity, Unicode identifiers, and diagnostics follow the
// regular language implementation. Invalid UTF-8 remains the responsibility
// of the lexer that produced the outer STRING token and is not reported again
// by this internal lexical pass.
func (p *Parser) parseStringLiteral(token Token) *StringLiteral {
	value := token.Lexeme
	if len(value) >= 2 {
		value = value[1 : len(value)-1]
	}

	literal := &StringLiteral{
		Value:    value,
		Raw:      token.Lexeme,
		Position: positionOf(token),
	}

	textStart := 0
	for current := 0; current < len(value); {
		character, size := utf8.DecodeRuneInString(value[current:])
		if character != '$' {
			current += size
			continue
		}

		nextIndex := current + size
		if nextIndex >= len(value) {
			current = nextIndex
			continue
		}
		next, nextSize := utf8.DecodeRuneInString(value[nextIndex:])

		if next == '{' {
			p.appendStringTextPart(literal, token, value, textStart, current)
			expressionStart := nextIndex + nextSize
			closing, nested, comment, found := findInterpolationClosing(value, expressionStart)
			if comment >= 0 {
				position := stringContentPosition(token, value, comment)
				p.addDiagnostic(
					"Coloque o comentário fora da parte entre ${ e }.",
					tokenAtPosition(TokenString, "#", position),
					hintInterpolationComment,
				)

				end := len(value)
				if found {
					end = closing + 1
				}
				literal.Parts = append(literal.Parts, &StringExpressionPart{
					Raw:      value[current:end],
					Position: stringContentPosition(token, value, current),
				})
				if !found {
					return literal
				}
				current = end
				textStart = current
				continue
			}
			if !found {
				position := stringContentPosition(token, value, current)
				p.addDiagnostic(
					"Falta } para fechar a parte do texto que começa com ${.",
					tokenAtPosition(TokenString, "${", position),
					hintInterpolationClose,
				)
				literal.Parts = append(literal.Parts, &StringExpressionPart{
					Raw:      value[current:],
					Position: position,
				})
				return literal
			}

			raw := value[current : closing+1]
			part := &StringExpressionPart{
				Raw:      raw,
				Position: stringContentPosition(token, value, current),
			}
			if nested >= 0 {
				position := stringContentPosition(token, value, nested)
				p.addDiagnostic(
					"Interpolações aninhadas ainda não são suportadas dentro de '${...}'.",
					tokenAtPosition(TokenString, "${", position),
					hintNestedInterpolation,
				)
			} else {
				expressionPosition := stringContentPosition(token, value, expressionStart)
				part.Expression = p.parseInterpolationExpression(
					value[expressionStart:closing],
					expressionPosition,
				)
			}
			literal.Parts = append(literal.Parts, part)
			current = closing + 1
			textStart = current
			continue
		}

		if isIdentifierStart(next) {
			identifierEnd := nextIndex + nextSize
			for identifierEnd < len(value) {
				part, partSize := utf8.DecodeRuneInString(value[identifierEnd:])
				if !isIdentifierPart(part) {
					break
				}
				identifierEnd += partSize
			}

			name := value[nextIndex:identifierEnd]
			if identifierType(name) != TokenIdentifier {
				p.appendStringTextPart(literal, token, value, textStart, current)
				position := stringContentPosition(token, value, nextIndex)
				p.addDiagnostic(
					fmt.Sprintf("Depois de $, escreva o nome de uma variável. %q é uma palavra reservada.", name),
					tokenAtPosition(identifierType(name), name, position),
					hintInterpolationName,
				)
				p.appendStringTextPart(literal, token, value, current, identifierEnd)
				current = identifierEnd
				textStart = current
				continue
			}

			p.appendStringTextPart(literal, token, value, textStart, current)
			literal.Parts = append(literal.Parts, &StringIdentifierPart{
				Raw:           value[current:identifierEnd],
				Name:          name,
				CanonicalName: normalizeIdentifier(name),
				Position:      stringContentPosition(token, value, nextIndex),
			})
			current = identifierEnd
			textStart = current
			continue
		}

		// A dollar sign that does not begin either documented interpolation
		// form remains part of the literal text for backward compatibility.
		current = nextIndex
	}

	p.appendStringTextPart(literal, token, value, textStart, len(value))
	return literal
}

func (p *Parser) appendStringTextPart(
	literal *StringLiteral,
	token Token,
	value string,
	start, end int,
) {
	if start >= end {
		return
	}
	literal.Parts = append(literal.Parts, &StringTextPart{
		Value:    value[start:end],
		Position: stringContentPosition(token, value, start),
	})
}

// findInterpolationClosing balances nested ${ markers and records the first
// forbidden comment marker before the internal lexer can discard it. Ordinary
// braces are not expression tokens and will be diagnosed later by that lexer.
// Delimiter balancing continues after a comment marker only for recovery; the
// caller reports the comment once and does not parse the damaged expression.
func findInterpolationClosing(value string, start int) (closing, nested, comment int, found bool) {
	depth := 1
	nested = -1
	comment = -1
	for current := start; current < len(value); {
		character, size := utf8.DecodeRuneInString(value[current:])
		if character == '#' && comment < 0 {
			comment = current
		}
		if character == '$' {
			nextIndex := current + size
			if nextIndex < len(value) {
				next, nextSize := utf8.DecodeRuneInString(value[nextIndex:])
				if next == '{' {
					if nested < 0 {
						nested = current
					}
					depth++
					current = nextIndex + nextSize
					continue
				}
			}
		}
		if character == '}' {
			depth--
			if depth == 0 {
				return current, nested, comment, true
			}
		}
		current += size
	}
	return 0, nested, comment, false
}

func (p *Parser) parseInterpolationExpression(source string, position SourcePosition) Expression {
	trimmed, leadingColumns := trimInterpolationWhitespace(source)
	expressionPosition := SourcePosition{
		Line:   position.Line,
		Column: position.Column + leadingColumns,
	}
	if trimmed == "" {
		p.addDiagnostic(
			"Escreva um valor ou cálculo entre ${ e }.",
			tokenAtPosition(TokenEOF, "", expressionPosition),
			hintInterpolationValue,
		)
		return nil
	}

	lexicalSource, containsInvalidUTF8 := interpolationLexicalSource(trimmed)
	lexer := NewLexer(lexicalSource)
	if p.hints != nil {
		// The embedded lexer reports relative positions. Use its hints after
		// translating the diagnostic back to the outer source.
		lexer.hints = make(diagnosticHints)
	}
	tokens, lexicalDiagnostics := lexer.ScanTokens()
	for _, diagnostic := range lexicalDiagnostics {
		hint := lexer.hints[diagnostic]
		if hint.Code == hintUnknownSymbol.Code {
			hint = hintInterpolationSymbol
		}
		diagnostic.Line = expressionPosition.Line
		diagnostic.Column += expressionPosition.Column - 1
		p.diagnostics = append(p.diagnostics, diagnostic)
		p.hints.record(diagnostic, hint)
	}
	if containsInvalidUTF8 || len(lexicalDiagnostics) > 0 {
		return nil
	}

	mapped := make([]Token, 0, len(tokens))
	for _, token := range tokens {
		if token.Type == TokenNewline {
			continue
		}
		token.Line = expressionPosition.Line
		token.Column = expressionPosition.Column + token.Column - 1
		mapped = append(mapped, token)
	}

	embedded := NewParser(mapped)
	embedded.hints = p.hints
	if !isExpressionStart(embedded.peek().Type) {
		embedded.addDiagnostic(
			"Escreva um valor ou cálculo válido entre ${ e }.",
			embedded.peek(),
			hintInterpolationValue,
		)
		p.diagnostics = append(p.diagnostics, embedded.diagnostics...)
		return nil
	}

	expression := embedded.parseExpression()
	if expression != nil && !embedded.isAtEnd() {
		embedded.addDiagnostic(
			fmt.Sprintf(
				"O trecho %s não era esperado depois do cálculo entre ${ e }.",
				describeToken(embedded.peek()),
			),
			embedded.peek(),
			hintInterpolationValue,
		)
	}
	p.diagnostics = append(p.diagnostics, embedded.diagnostics...)
	return expression
}

// interpolationLexicalSource replaces each invalid byte with one ASCII space
// before the internal lexical pass. The outer lexer already diagnosed those
// bytes while scanning the complete STRING token. One byte becomes one source
// column in both representations, so diagnostics exclusive to the embedded
// expression keep their original positions. The caller still abandons the
// expression when invalid UTF-8 was present, preventing syntax cascades caused
// by treating the replacement as meaningful source.
func interpolationLexicalSource(source string) (lexicalSource string, containsInvalidUTF8 bool) {
	if utf8.ValidString(source) {
		return source, false
	}

	sanitized := []byte(source)
	for current := 0; current < len(sanitized); {
		character, size := utf8.DecodeRune(sanitized[current:])
		if character == utf8.RuneError && size == 1 {
			sanitized[current] = ' '
			containsInvalidUTF8 = true
		}
		current += size
	}
	return string(sanitized), containsInvalidUTF8
}

func trimInterpolationWhitespace(source string) (trimmed string, leadingColumns int) {
	start := 0
	for start < len(source) {
		character, size := utf8.DecodeRuneInString(source[start:])
		if character != ' ' && character != '\t' {
			break
		}
		start += size
		leadingColumns++
	}

	end := len(source)
	for end > start {
		character, size := utf8.DecodeLastRuneInString(source[:end])
		if character != ' ' && character != '\t' {
			break
		}
		end -= size
	}
	return source[start:end], leadingColumns
}

func stringContentPosition(token Token, value string, byteIndex int) SourcePosition {
	return SourcePosition{
		Line:   token.Line,
		Column: token.Column + 1 + utf8.RuneCountInString(value[:byteIndex]),
	}
}

func tokenAtPosition(tokenType TokenType, lexeme string, position SourcePosition) Token {
	return Token{
		Type:   tokenType,
		Lexeme: lexeme,
		Line:   position.Line,
		Column: position.Column,
	}
}
