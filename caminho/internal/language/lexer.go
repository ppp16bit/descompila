package language

import (
	"fmt"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const tabWidth = 8

// Lexer converts Caminho source code into tokens and lexical diagnostics.
//
// source is the only complete copy of the program kept by the lexer. Byte
// offsets identify logical lines and lexemes in that string. Inside a line,
// UTF-8 is decoded one rune at a time so source columns count characters rather
// than encoded bytes.
//
// indentStack stores the widths of blocks that are still open. Its first item
// is always zero, representing the top level. Tabs advance indentation to the
// next tab stop, while each tab still occupies one source column.
type Lexer struct {
	source      string
	current     int
	lineEnd     int
	line        int
	column      int
	braceDepth  int // Physical line breaks inside collection initializers are whitespace.
	indentStack []int
	tokens      []Token
	diagnostics []Diagnostic
	hints       diagnosticHints
	finished    bool
}

// NewLexer creates a lexer positioned at line 1, column 1 of the source code.
func NewLexer(source string) *Lexer {
	return &Lexer{
		source:      source,
		line:        1,
		column:      1,
		indentStack: []int{0},
	}
}

// Lex converts all source code into tokens in a single call.
func Lex(source string) ([]Token, []Diagnostic) {
	return NewLexer(source).ScanTokens()
}

// ScanTokens processes one logical line at a time and always ends the result
// with EOF. The line boundaries are byte offsets into source; no split strings
// or whole-source rune slice are created.
//
// Scanning continues after a lexical error whenever the next character or line
// is still safe to inspect, allowing several useful diagnostics in one run.
func (l *Lexer) ScanTokens() ([]Token, []Diagnostic) {
	if l.finished {
		return l.tokens, l.diagnostics
	}

	lineStart := 0
	for lineStart < len(l.source) {
		lineEnd, nextLineStart := l.findLineEnd(lineStart)
		l.current = lineStart
		l.lineEnd = lineEnd
		l.column = 1

		lineHasCode := l.scanLine()
		if lineHasCode && l.braceDepth == 0 {
			l.addTokenAt(TokenNewline, "", "", l.line, l.column)
		}

		if nextLineStart == lineEnd {
			break
		}

		lineStart = nextLineStart
		l.line++
		l.column = 1
	}

	l.finish()
	return l.tokens, l.diagnostics
}

// findLineEnd returns the end of the current line content and the beginning of
// the next line. LF and CRLF are consumed as one line break. A bare CR remains
// supported as a line break for compatibility with the original lexer.
func (l *Lexer) findLineEnd(start int) (lineEnd, nextLineStart int) {
	lineEnd = start
	for lineEnd < len(l.source) {
		switch l.source[lineEnd] {
		case '\n':
			return lineEnd, lineEnd + 1
		case '\r':
			nextLineStart = lineEnd + 1
			if nextLineStart < len(l.source) && l.source[nextLineStart] == '\n' {
				nextLineStart++
			}
			return lineEnd, nextLineStart
		default:
			lineEnd++
		}
	}

	return lineEnd, lineEnd
}

// scanLine measures indentation and scans every token before the physical line
// break. Blank and comment-only lines return false, so they neither produce a
// NEWLINE token nor change indentation.
func (l *Lexer) scanLine() bool {
	indentation := 0

	for l.current < l.lineEnd {
		character, _ := l.peekRune()
		switch character {
		case ' ':
			indentation++
			l.advanceRune()
		case '\t':
			indentation += tabWidth - indentation%tabWidth
			l.advanceRune()
		default:
			goto indentationComplete
		}
	}

indentationComplete:
	if l.current == l.lineEnd {
		return false
	}

	character, _ := l.peekRune()
	if character == '#' {
		l.skipComment()
		return false
	}

	if l.braceDepth == 0 {
		l.applyIndentation(indentation)
	}
	for l.current < l.lineEnd {
		l.scanToken()
	}

	return true
}

// applyIndentation compares the line width with the blocks that are still open.
// A tab advances to the next column divisible by tabWidth. With a tabWidth of
// 8, for example, a tab at width 3 moves indentation to 8 rather than 11.
//
// When indentation decreases, the width must match a previously opened level.
// A width between two open levels closes the deeper block and produces a
// diagnostic because that width never began a block.
func (l *Lexer) applyIndentation(indentation int) {
	currentIndentation := l.indentStack[len(l.indentStack)-1]

	if indentation > currentIndentation {
		l.indentStack = append(l.indentStack, indentation)
		l.addTokenAt(TokenIndent, "", "", l.line, 1)
		return
	}

	if indentation == currentIndentation {
		return
	}

	for len(l.indentStack) > 1 && indentation < l.indentStack[len(l.indentStack)-1] {
		l.indentStack = l.indentStack[:len(l.indentStack)-1]
		l.addTokenAt(TokenDedent, "", "", l.line, 1)
	}

	if indentation != l.indentStack[len(l.indentStack)-1] {
		l.addDiagnostic(
			"A indentação desta linha não corresponde a nenhum bloco aberto.",
			l.line,
			1,
			hintIndentation,
		)
	}
}

// scanToken selects the scanner for the next character. Whitespace after the
// indentation only separates tokens and has no structural meaning.
func (l *Lexer) scanToken() {
	character, size := l.peekRune()

	switch {
	case character == ' ' || character == '\t':
		l.advanceRune()
	case character == '#':
		l.skipComment()
	case isIdentifierStart(character):
		l.scanIdentifier()
	case unicode.IsDigit(character):
		l.scanNumber()
	case character == '"':
		l.scanString()
	case character == utf8.RuneError && size == 1:
		l.reportInvalidUTF8()
	default:
		l.scanSymbol()
	}
}

func (l *Lexer) scanIdentifier() {
	start := l.current
	line, column := l.line, l.column

	for l.current < l.lineEnd {
		character, _ := l.peekRune()
		if !isIdentifierPart(character) {
			break
		}
		l.advanceRune()
	}

	lexeme := l.source[start:l.current]
	tokenType := identifierType(lexeme)
	canonical := ""
	if tokenType == TokenIdentifier {
		canonical = normalizeIdentifier(lexeme)
	}
	l.addTokenAt(tokenType, lexeme, canonical, line, column)
}

func (l *Lexer) scanNumber() {
	start := l.current
	line, column := l.line, l.column

	for l.current < l.lineEnd {
		character, _ := l.peekRune()
		if !unicode.IsDigit(character) {
			break
		}
		l.advanceRune()
	}

	// A dot belongs to the number only when followed by a digit. The explicit
	// ".." check preserves NUMBER RANGE NUMBER for an interval such as 1..5.
	character, _ := l.peekRune()
	nextCharacter, _ := l.peekNextRune()
	if character == '.' && nextCharacter != '.' && unicode.IsDigit(nextCharacter) {
		l.advanceRune()
		for l.current < l.lineEnd {
			character, _ = l.peekRune()
			if !unicode.IsDigit(character) {
				break
			}
			l.advanceRune()
		}
	}

	l.addTokenAt(TokenNumber, l.source[start:l.current], "", line, column)
}

// scanString keeps quotation marks in Lexeme. Strings cannot span lines and do
// not process escapes. Invalid UTF-8 is diagnosed without discarding the
// rest of the string, preserving the original bytes for student-facing output.
func (l *Lexer) scanString() {
	start := l.current
	line, column := l.line, l.column
	l.advanceRune()

	for l.current < l.lineEnd {
		character, size := l.peekRune()
		if character == '"' {
			l.advanceRune()
			l.addTokenAt(TokenString, l.source[start:l.current], "", line, column)
			return
		}
		if character == utf8.RuneError && size == 1 {
			l.reportInvalidUTF8()
			continue
		}
		l.advanceRune()
	}

	l.addDiagnostic("O texto iniciado aqui não foi fechado com aspas duplas.", line, column, hintUnclosedText)
}

// scanSymbol recognizes operators and delimiters. For symbols with one- and
// two-character forms, addOperatorToken consumes the optional equals sign.
func (l *Lexer) scanSymbol() {
	line, column := l.line, l.column
	start := l.current
	character, _ := l.advanceRune()

	switch character {
	case '+':
		l.addTokenAt(TokenPlus, l.source[start:l.current], "", line, column)
	case '-':
		l.addTokenAt(TokenMinus, l.source[start:l.current], "", line, column)
	case '*':
		l.addTokenAt(TokenStar, l.source[start:l.current], "", line, column)
	case '/':
		l.addTokenAt(TokenSlash, l.source[start:l.current], "", line, column)
	case '>':
		l.addOperatorToken(TokenGreater, TokenGreaterEqual, start, line, column)
	case '<':
		l.addOperatorToken(TokenLess, TokenLessEqual, start, line, column)
	case '=':
		l.addOperatorToken(TokenAssign, TokenEqualEqual, start, line, column)
	case '!':
		if l.matchRune('=') {
			l.addTokenAt(TokenNotEqual, l.source[start:l.current], "", line, column)
		} else {
			l.addDiagnostic("O símbolo '!' deve ser usado como '!='.", line, column, hintExclamation)
		}
	case ':':
		l.addTokenAt(TokenColon, l.source[start:l.current], "", line, column)
	case '.':
		if l.matchRune('.') {
			l.addTokenAt(TokenRange, l.source[start:l.current], "", line, column)
		} else {
			l.addDiagnostic("O símbolo '.' não é válido sozinho. Use '..' para criar um intervalo.", line, column, hintDot)
		}
	case '[':
		l.addTokenAt(TokenLeftBracket, l.source[start:l.current], "", line, column)
	case ']':
		l.addTokenAt(TokenRightBracket, l.source[start:l.current], "", line, column)
	case '{':
		l.braceDepth++
		l.addTokenAt(TokenLeftBrace, l.source[start:l.current], "", line, column)
	case '}':
		if l.braceDepth > 0 {
			l.braceDepth--
		}
		l.addTokenAt(TokenRightBrace, l.source[start:l.current], "", line, column)
	case ',':
		l.addTokenAt(TokenComma, l.source[start:l.current], "", line, column)
	case '(':
		l.addTokenAt(TokenLeftParen, l.source[start:l.current], "", line, column)
	case ')':
		l.addTokenAt(TokenRightParen, l.source[start:l.current], "", line, column)
	default:
		hint := hintUnknownSymbol
		if unicode.IsSpace(character) || unicode.Is(unicode.Cf, character) {
			hint = hintInvisibleCharacter
		}
		l.addDiagnostic(fmt.Sprintf("O símbolo %q não é reconhecido pela linguagem.", character), line, column, hint)
	}
}

func (l *Lexer) addOperatorToken(single, combined TokenType, start, line, column int) {
	tokenType := single
	if l.matchRune('=') {
		tokenType = combined
	}

	l.addTokenAt(tokenType, l.source[start:l.current], "", line, column)
}

// skipComment still decodes its contents so invalid UTF-8 is reported and EOF
// positions remain character-based. Comment text does not produce tokens.
func (l *Lexer) skipComment() {
	for l.current < l.lineEnd {
		character, size := l.peekRune()
		if character == utf8.RuneError && size == 1 {
			l.reportInvalidUTF8()
			continue
		}
		l.advanceRune()
	}
}

func (l *Lexer) reportInvalidUTF8() {
	line, column := l.line, l.column
	l.advanceRune()
	l.addDiagnostic("A entrada contém um byte que não forma um caractere UTF-8 válido.", line, column, hintInvalidUTF8)
}

// finish closes any remaining blocks and appends EOF. NEWLINE tokens represent
// logical command boundaries and intentionally do not retain line-break bytes.
func (l *Lexer) finish() {
	for len(l.indentStack) > 1 {
		l.indentStack = l.indentStack[:len(l.indentStack)-1]
		l.addTokenAt(TokenDedent, "", "", l.line, l.column)
	}

	l.addTokenAt(TokenEOF, "", "", l.line, l.column)
	l.finished = true
}

func (l *Lexer) addTokenAt(tokenType TokenType, lexeme, canonical string, line, column int) {
	l.tokens = append(l.tokens, Token{
		Type:      tokenType,
		Lexeme:    lexeme,
		Canonical: canonical,
		Line:      line,
		Column:    column,
	})
}

func (l *Lexer) addDiagnostic(message string, line, column int, hint DiagnosticHint) {
	issue := Diagnostic{Message: message, Line: line, Column: column}
	l.diagnostics = append(l.diagnostics, issue)
	l.hints.record(issue, hint)
}

// advanceRune consumes one decoded character. DecodeRuneInString returns size
// one for an invalid leading byte, which guarantees forward progress even when
// the source is malformed.
func (l *Lexer) advanceRune() (rune, int) {
	character, size := l.peekRune()
	if size == 0 {
		return 0, 0
	}

	l.current += size
	l.column++
	return character, size
}

func (l *Lexer) matchRune(expected rune) bool {
	character, _ := l.peekRune()
	if character != expected {
		return false
	}

	l.advanceRune()
	return true
}

func (l *Lexer) peekRune() (rune, int) {
	if l.current >= l.lineEnd {
		return 0, 0
	}

	return utf8.DecodeRuneInString(l.source[l.current:l.lineEnd])
}

func (l *Lexer) peekNextRune() (rune, int) {
	_, currentSize := l.peekRune()
	if currentSize == 0 || l.current+currentSize >= l.lineEnd {
		return 0, 0
	}

	return utf8.DecodeRuneInString(l.source[l.current+currentSize : l.lineEnd])
}

func isIdentifierStart(character rune) bool {
	return character == '_' || unicode.IsLetter(character)
}

func isIdentifierPart(character rune) bool {
	return isIdentifierStart(character) ||
		unicode.IsDigit(character) ||
		unicode.IsMark(character)
}

func normalizeIdentifier(identifier string) string {
	if norm.NFC.IsNormalString(identifier) {
		return identifier
	}

	return norm.NFC.String(identifier)
}
