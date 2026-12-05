package language

import (
	"strings"
	"testing"
)

func Lex(source string) ([]Token, []Diagnostic) {
	return NewLexer(source).ScanTokens()
}

func TestLexerRecognizesReservedWords(t *testing.T) {
	source := "var numero texto logico verdadeiro falso se senao para em enquanto repita pare leia escreva e ou nao fim Var"
	tokens, diagnostics := Lex(source)

	assertNoDiagnostics(t, diagnostics)
	assertTokenTypes(t, tokens, []TokenType{
		TokenVar,
		TokenNumero,
		TokenTexto,
		TokenLogico,
		TokenVerdadeiro,
		TokenFalso,
		TokenSe,
		TokenSenao,
		TokenPara,
		TokenEm,
		TokenEnquanto,
		TokenRepita,
		TokenPare,
		TokenLeia,
		TokenEscreva,
		TokenE,
		TokenOu,
		TokenNao,
		TokenIdentifier,
		TokenIdentifier,
		TokenNewline,
		TokenEOF,
	})

	if tokens[18].Lexeme != "fim" || tokens[19].Lexeme != "Var" {
		t.Fatalf("unexpected identifiers: %q and %q", tokens[18].Lexeme, tokens[19].Lexeme)
	}
}

func TestLexerRecognizesLiteralsAndDistinguishesDecimalFromRange(t *testing.T) {
	source := strings.Join([]string{
		`var idade: numero = 10`,
		`var altura = 1.5`,
		`para i em 1..3:`,
		`    escreva "Olá, $nome ${1 + 2}" # comentário ignorado`,
	}, "\n")

	tokens, diagnostics := Lex(source)

	assertNoDiagnostics(t, diagnostics)
	assertTokenTypes(t, tokens, []TokenType{
		TokenVar, TokenIdentifier, TokenColon, TokenNumero, TokenAssign, TokenNumber, TokenNewline,
		TokenVar, TokenIdentifier, TokenAssign, TokenNumber, TokenNewline,
		TokenPara, TokenIdentifier, TokenEm, TokenNumber, TokenRange, TokenNumber, TokenColon, TokenNewline,
		TokenIndent, TokenEscreva, TokenString, TokenNewline,
		TokenDedent, TokenEOF,
	})

	if tokens[10].Lexeme != "1.5" {
		t.Fatalf("unexpected decimal number: %q", tokens[10].Lexeme)
	}
	if tokens[15].Lexeme != "1" || tokens[16].Lexeme != ".." || tokens[17].Lexeme != "3" {
		t.Fatalf("unexpected range: %q %q %q", tokens[15].Lexeme, tokens[16].Lexeme, tokens[17].Lexeme)
	}
	if tokens[22].Lexeme != `"Olá, $nome ${1 + 2}"` {
		t.Fatalf("unexpected string: %q", tokens[22].Lexeme)
	}
}

func TestLexerRecognizesAllOperatorsAndDelimiters(t *testing.T) {
	tokens, diagnostics := Lex("+ - * / > < >= <= == != = : .. ( )\n")

	assertNoDiagnostics(t, diagnostics)
	assertTokenTypes(t, tokens, []TokenType{
		TokenPlus,
		TokenMinus,
		TokenStar,
		TokenSlash,
		TokenGreater,
		TokenLess,
		TokenGreaterEqual,
		TokenLessEqual,
		TokenEqualEqual,
		TokenNotEqual,
		TokenAssign,
		TokenColon,
		TokenRange,
		TokenLeftParen,
		TokenRightParen,
		TokenNewline,
		TokenEOF,
	})
}

func TestLexerProducesIndentationTokens(t *testing.T) {
	source := "se idade >= 18:\n    escreva \"Maior de idade\"\nsenao:\n    escreva \"Menor de idade\""
	tokens, diagnostics := Lex(source)

	assertNoDiagnostics(t, diagnostics)
	assertTokenTypes(t, tokens, []TokenType{
		TokenSe,
		TokenIdentifier,
		TokenGreaterEqual,
		TokenNumber,
		TokenColon,
		TokenNewline,
		TokenIndent,
		TokenEscreva,
		TokenString,
		TokenNewline,
		TokenDedent,
		TokenSenao,
		TokenColon,
		TokenNewline,
		TokenIndent,
		TokenEscreva,
		TokenString,
		TokenNewline,
		TokenDedent,
		TokenEOF,
	})

	assertPosition(t, tokens[0], 1, 1)
	assertPosition(t, tokens[1], 1, 4)
	assertPosition(t, tokens[2], 1, 10)
	assertPosition(t, tokens[6], 2, 1)
	assertPosition(t, tokens[7], 2, 5)
	assertPosition(t, tokens[10], 3, 1)
	assertPosition(t, tokens[11], 3, 1)
}

func TestLexerIgnoresBlankAndCommentOnlyLinesForIndentation(t *testing.T) {
	source := strings.Join([]string{
		"# comentário inicial",
		"se verdadeiro:",
		"    # comentário dentro do bloco",
		"    escreva \"a\"",
		"",
		"    se falso:",
		"        escreva \"b\"",
		"escreva \"fim\"",
	}, "\n")

	tokens, diagnostics := Lex(source)

	assertNoDiagnostics(t, diagnostics)
	assertTokenTypes(t, tokens, []TokenType{
		TokenSe, TokenVerdadeiro, TokenColon, TokenNewline,
		TokenIndent, TokenEscreva, TokenString, TokenNewline,
		TokenSe, TokenFalso, TokenColon, TokenNewline,
		TokenIndent, TokenEscreva, TokenString, TokenNewline,
		TokenDedent, TokenDedent, TokenEscreva, TokenString, TokenNewline,
		TokenEOF,
	})
}

func TestLexerReportsClearDiagnostics(t *testing.T) {
	tests := []struct {
		name        string
		source      string
		wantLine    int
		wantColumn  int
		messagePart string
	}{
		{
			name:        "unknown symbol",
			source:      "escreva @",
			wantLine:    1,
			wantColumn:  9,
			messagePart: "não é reconhecido",
		},
		{
			name:        "unterminated string",
			source:      `escreva "texto`,
			wantLine:    1,
			wantColumn:  9,
			messagePart: "não foi fechado",
		},
		{
			name: "inconsistent dedent",
			source: strings.Join([]string{
				"se verdadeiro:",
				"    se falso:",
				"        escreva \"x\"",
				"      escreva \"y\"",
			}, "\n"),
			wantLine:    4,
			wantColumn:  1,
			messagePart: "não corresponde a nenhum bloco aberto",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, diagnostics := Lex(test.source)
			if len(diagnostics) != 1 {
				t.Fatalf("diagnostic count = %d, want 1: %#v", len(diagnostics), diagnostics)
			}

			diagnostic := diagnostics[0]
			if diagnostic.Line != test.wantLine || diagnostic.Column != test.wantColumn {
				t.Fatalf(
					"diagnostic position = %d:%d, want %d:%d",
					diagnostic.Line,
					diagnostic.Column,
					test.wantLine,
					test.wantColumn,
				)
			}
			if !strings.Contains(diagnostic.Message, test.messagePart) {
				t.Fatalf("message %q does not contain %q", diagnostic.Message, test.messagePart)
			}
			if !strings.Contains(diagnostic.Error(), "Erro na linha") {
				t.Fatalf("unexpected formatted diagnostic: %q", diagnostic.Error())
			}
		})
	}
}

func TestLexerRecognizesUnicodeIdentifiers(t *testing.T) {
	source := "var ação = verdadeiro\n" +
		"var média = 8.5\n" +
		"var número2 = 10\n" +
		"var média_final = 7\n" +
		"var _situação٢ = falso"
	tokens, diagnostics := Lex(source)

	assertNoDiagnostics(t, diagnostics)
	identifiers := tokensOfType(tokens, TokenIdentifier)
	want := []string{"ação", "média", "número2", "média_final", "_situação٢"}
	if len(identifiers) != len(want) {
		t.Fatalf("identifier count = %d, want %d: %#v", len(identifiers), len(want), identifiers)
	}

	for index, expected := range want {
		if identifiers[index].Lexeme != expected {
			t.Fatalf("identifier %d lexeme = %q, want %q", index, identifiers[index].Lexeme, expected)
		}
		if identifiers[index].Canonical != expected {
			t.Fatalf("identifier %d canonical name = %q, want %q", index, identifiers[index].Canonical, expected)
		}
	}
}

func TestLexerNormalizesIdentifiersToNFCAndPreservesOriginalLexeme(t *testing.T) {
	composed := "média"
	decomposed := "me\u0301dia"
	tokens, diagnostics := Lex("var " + composed + " = 1\nvar " + decomposed + " = 2")

	assertNoDiagnostics(t, diagnostics)
	identifiers := tokensOfType(tokens, TokenIdentifier)
	if len(identifiers) != 2 {
		t.Fatalf("identifier count = %d, want 2: %#v", len(identifiers), identifiers)
	}
	if identifiers[0].Canonical != identifiers[1].Canonical {
		t.Fatalf(
			"canonical names differ: %q and %q",
			identifiers[0].Canonical,
			identifiers[1].Canonical,
		)
	}
	if identifiers[0].Canonical != composed {
		t.Fatalf("canonical name = %q, want %q", identifiers[0].Canonical, composed)
	}
	if identifiers[0].Lexeme != composed || identifiers[1].Lexeme != decomposed {
		t.Fatalf(
			"original lexemes were not preserved: %q and %q",
			identifiers[0].Lexeme,
			identifiers[1].Lexeme,
		)
	}

	// Normalization does not rewrite source positions. The decomposed accent is
	// one decoded rune, so '=' follows the six-rune identifier at column 12.
	assignments := tokensOfType(tokens, TokenAssign)
	assertPosition(t, assignments[1], 2, 12)
}

func TestLexerDoesNotConfuseUnicodeIdentifierWithReservedWord(t *testing.T) {
	tokens, diagnostics := Lex("var vɑr = 1\nvar Var = 2")

	assertNoDiagnostics(t, diagnostics)
	identifiers := tokensOfType(tokens, TokenIdentifier)
	if len(identifiers) != 2 {
		t.Fatalf("identifier count = %d, want 2: %#v", len(identifiers), identifiers)
	}
	if identifiers[0].Lexeme != "vɑr" || identifiers[1].Lexeme != "Var" {
		t.Fatalf("unexpected identifiers: %#v", identifiers)
	}
}

func TestLexerCountsColumnsByDecodedUnicodeCharacters(t *testing.T) {
	tokens, diagnostics := Lex("var média = ação @")

	if len(diagnostics) != 1 {
		t.Fatalf("diagnostic count = %d, want 1: %#v", len(diagnostics), diagnostics)
	}
	if diagnostics[0].Line != 1 || diagnostics[0].Column != 18 {
		t.Fatalf(
			"unknown symbol position = %d:%d, want 1:18",
			diagnostics[0].Line,
			diagnostics[0].Column,
		)
	}

	identifiers := tokensOfType(tokens, TokenIdentifier)
	assertPosition(t, identifiers[0], 1, 5)
	assertPosition(t, identifiers[1], 1, 13)
}

func TestLexerSupportsLineEndingsAndMissingFinalBreak(t *testing.T) {
	tests := []struct {
		name           string
		source         string
		wantSecondLine int
		wantEOFLine    int
		wantEOFColumn  int
	}{
		{
			name:           "LF",
			source:         "escreva 1\nescreva 2\n",
			wantSecondLine: 2,
			wantEOFLine:    3,
			wantEOFColumn:  1,
		},
		{
			name:           "CRLF",
			source:         "escreva 1\r\nescreva 2\r\n",
			wantSecondLine: 2,
			wantEOFLine:    3,
			wantEOFColumn:  1,
		},
		{
			name:           "bare CR",
			source:         "escreva 1\rescreva 2\r",
			wantSecondLine: 2,
			wantEOFLine:    3,
			wantEOFColumn:  1,
		},
		{
			name:           "without final break",
			source:         "escreva 1\nescreva 2",
			wantSecondLine: 2,
			wantEOFLine:    2,
			wantEOFColumn:  10,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tokens, diagnostics := Lex(test.source)
			assertNoDiagnostics(t, diagnostics)

			shows := tokensOfType(tokens, TokenEscreva)
			if len(shows) != 2 {
				t.Fatalf("show token count = %d, want 2", len(shows))
			}
			assertPosition(t, shows[1], test.wantSecondLine, 1)

			newlines := tokensOfType(tokens, TokenNewline)
			if len(newlines) != 2 {
				t.Fatalf("newline count = %d, want 2", len(newlines))
			}
			for index, newline := range newlines {
				if newline.Lexeme != "" {
					t.Fatalf("newline %d has unnecessary lexeme %q", index, newline.Lexeme)
				}
			}

			eof := tokens[len(tokens)-1]
			assertPosition(t, eof, test.wantEOFLine, test.wantEOFColumn)
		})
	}
}

func TestLexerBlankAndCommentOnlyLinesDoNotChangeIndentation(t *testing.T) {
	source := "se verdadeiro:\n" +
		"    escreva \"a\"\n" +
		"\n" +
		"        # comentário com indentação diferente\n" +
		"    escreva \"b\"\n" +
		"escreva \"fim\""
	tokens, diagnostics := Lex(source)

	assertNoDiagnostics(t, diagnostics)
	assertTokenTypes(t, tokens, []TokenType{
		TokenSe, TokenVerdadeiro, TokenColon, TokenNewline,
		TokenIndent, TokenEscreva, TokenString, TokenNewline,
		TokenEscreva, TokenString, TokenNewline,
		TokenDedent, TokenEscreva, TokenString, TokenNewline,
		TokenEOF,
	})
}

func TestLexerEmitsMultipleIndentAndDedentTokens(t *testing.T) {
	source := "se verdadeiro:\n" +
		"    se falso:\n" +
		"        escreva \"interno\"\n" +
		"escreva \"fim\""
	tokens, diagnostics := Lex(source)

	assertNoDiagnostics(t, diagnostics)
	assertTokenTypes(t, tokens, []TokenType{
		TokenSe, TokenVerdadeiro, TokenColon, TokenNewline,
		TokenIndent, TokenSe, TokenFalso, TokenColon, TokenNewline,
		TokenIndent, TokenEscreva, TokenString, TokenNewline,
		TokenDedent, TokenDedent, TokenEscreva, TokenString, TokenNewline,
		TokenEOF,
	})

	for _, token := range tokens {
		if (token.Type == TokenNewline || token.Type == TokenIndent || token.Type == TokenDedent || token.Type == TokenEOF) && token.Lexeme != "" {
			t.Fatalf("structural token %s has unnecessary lexeme %q", token.Type, token.Lexeme)
		}
	}
}

func TestLexerPreservesTabIndentationBehavior(t *testing.T) {
	source := "se verdadeiro:\n\tescreva 1\n        escreva 2\nescreva 3"
	tokens, diagnostics := Lex(source)

	assertNoDiagnostics(t, diagnostics)
	indents := tokensOfType(tokens, TokenIndent)
	dedents := tokensOfType(tokens, TokenDedent)
	if len(indents) != 1 || len(dedents) != 1 {
		t.Fatalf("indent/dedent count = %d/%d, want 1/1", len(indents), len(dedents))
	}

	shows := tokensOfType(tokens, TokenEscreva)
	assertPosition(t, shows[0], 2, 2)
	assertPosition(t, shows[1], 3, 9)
}

func TestLexerAcceptsSpecifiedUnicodePrograms(t *testing.T) {
	programs := []string{
		"var média = 8.5\nvar aprovação = média >= 7\nescreva \"Resultado\"",
		"var ação = verdadeiro\nse ação:\n    escreva \"Executando\"",
	}

	for _, source := range programs {
		tokens, diagnostics := Lex(source)
		assertNoDiagnostics(t, diagnostics)
		if len(tokens) == 0 || tokens[len(tokens)-1].Type != TokenEOF {
			t.Fatalf("program does not end in EOF: %#v", tokens)
		}
	}
}

func TestLexerReportsInvalidUTF8AndContinues(t *testing.T) {
	source := "var ação = " + string([]byte{0xff}) + "\nescreva 1"
	tokens, diagnostics := Lex(source)

	if len(diagnostics) != 1 {
		t.Fatalf("diagnostic count = %d, want 1: %#v", len(diagnostics), diagnostics)
	}
	if diagnostics[0].Line != 1 || diagnostics[0].Column != 12 {
		t.Fatalf(
			"invalid UTF-8 position = %d:%d, want 1:12",
			diagnostics[0].Line,
			diagnostics[0].Column,
		)
	}
	if !strings.Contains(diagnostics[0].Message, "UTF-8") {
		t.Fatalf("unexpected diagnostic: %#v", diagnostics[0])
	}

	shows := tokensOfType(tokens, TokenEscreva)
	if len(shows) != 1 {
		t.Fatalf("lexer did not continue on the next line: %#v", tokens)
	}
	assertPosition(t, shows[0], 2, 1)
}

func TestLexerAccumulatesSafeDiagnostics(t *testing.T) {
	source := "escreva @\nvar x = " + string([]byte{0xff})
	_, diagnostics := Lex(source)

	if len(diagnostics) != 2 {
		t.Fatalf("diagnostic count = %d, want 2: %#v", len(diagnostics), diagnostics)
	}
	if diagnostics[0].Line != 1 || diagnostics[1].Line != 2 {
		t.Fatalf("unexpected diagnostic lines: %#v", diagnostics)
	}
}

func TestLexerHandlesLineLongerThanScannerDefaultLimit(t *testing.T) {
	identifier := "nome_" + strings.Repeat("a", 70*1024)
	tokens, diagnostics := Lex("var " + identifier + " = 1")

	assertNoDiagnostics(t, diagnostics)
	identifiers := tokensOfType(tokens, TokenIdentifier)
	if len(identifiers) != 1 || identifiers[0].Lexeme != identifier {
		t.Fatalf("long identifier was not preserved")
	}
}

func TestLexerDoesNotIncludeDollarSignInIdentifier(t *testing.T) {
	_, diagnostics := Lex("var nome$ = 1")

	if len(diagnostics) != 1 {
		t.Fatalf("diagnostic count = %d, want 1: %#v", len(diagnostics), diagnostics)
	}
	if diagnostics[0].Line != 1 || diagnostics[0].Column != 9 {
		t.Fatalf("dollar position = %d:%d, want 1:9", diagnostics[0].Line, diagnostics[0].Column)
	}
}

func tokensOfType(tokens []Token, tokenType TokenType) []Token {
	var selected []Token
	for _, token := range tokens {
		if token.Type == tokenType {
			selected = append(selected, token)
		}
	}
	return selected
}

func assertNoDiagnostics(t *testing.T, diagnostics []Diagnostic) {
	t.Helper()

	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", diagnostics)
	}
}

func assertTokenTypes(t *testing.T, tokens []Token, expected []TokenType) {
	t.Helper()

	if len(tokens) != len(expected) {
		t.Fatalf("token count = %d, want %d\ntokens: %#v", len(tokens), len(expected), tokens)
	}

	for index, expectedType := range expected {
		if tokens[index].Type != expectedType {
			t.Fatalf(
				"token %d has type %s (%q), want %s",
				index,
				tokens[index].Type,
				tokens[index].Lexeme,
				expectedType,
			)
		}
	}
}

func assertPosition(t *testing.T, token Token, expectedLine, expectedColumn int) {
	t.Helper()

	if token.Line != expectedLine || token.Column != expectedColumn {
		t.Fatalf(
			"position of %s (%q) = %d:%d, want %d:%d",
			token.Type,
			token.Lexeme,
			token.Line,
			token.Column,
			expectedLine,
			expectedColumn,
		)
	}
}
