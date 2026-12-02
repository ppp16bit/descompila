package language

// TokenType represents the category of a source fragment recognized by the lexer.
//
// The parser uses the category, rather than the original text, to decide how to
// read the program. For example, both "age" and "name" produce TokenIdentifier,
// while the reserved word "var" produces TokenVar.
type TokenType string

const (
	// Structural tokens do not necessarily correspond to a character. They tell
	// the parser where lines end and where blocks begin or end.
	TokenEOF     TokenType = "EOF"
	TokenNewline TokenType = "NEWLINE"
	TokenIndent  TokenType = "INDENT"
	TokenDedent  TokenType = "DEDENT"

	// Name and literal-value tokens preserve the text written by the student.
	TokenIdentifier TokenType = "IDENTIFIER"
	TokenNumber     TokenType = "NUMBER"
	TokenString     TokenType = "STRING"

	// Each reserved word has its own type so the parser can distinguish commands,
	// types, and logical operators from identifiers.
	TokenVar        TokenType = "VAR"
	TokenNumero     TokenType = "NUMERO"
	TokenTexto      TokenType = "TEXTO"
	TokenLogico     TokenType = "LOGICO"
	TokenVerdadeiro TokenType = "VERDADEIRO"
	TokenFalso      TokenType = "FALSO"
	TokenSe         TokenType = "SE"
	TokenSenao      TokenType = "SENAO"
	TokenPara       TokenType = "PARA"
	TokenEm         TokenType = "EM"
	TokenEnquanto   TokenType = "ENQUANTO"
	TokenRepita     TokenType = "REPITA"
	TokenPare       TokenType = "PARE"
	TokenLeia       TokenType = "LEIA"
	TokenEscreva    TokenType = "ESCREVA"
	TokenEscolha    TokenType = "ESCOLHA"
	TokenCaso       TokenType = "CASO"
	TokenOutro      TokenType = "OUTRO"
	TokenFuncao     TokenType = "FUNCAO"
	TokenComo       TokenType = "COMO"
	TokenRetorne    TokenType = "RETORNE"
	TokenE          TokenType = "E"
	TokenOu         TokenType = "OU"
	TokenNao        TokenType = "NAO"

	// Operators and delimiters represent grammar symbols. Two-character
	// operators, such as >= and !=, are emitted as a single token.
	TokenLeftBracket  TokenType = "LEFT_BRACKET"
	TokenRightBracket TokenType = "RIGHT_BRACKET"
	TokenLeftBrace    TokenType = "LEFT_BRACE"
	TokenRightBrace   TokenType = "RIGHT_BRACE"
	TokenComma        TokenType = "COMMA"
	TokenPlus         TokenType = "PLUS"
	TokenMinus        TokenType = "MINUS"
	TokenStar         TokenType = "STAR"
	TokenSlash        TokenType = "SLASH"
	TokenGreater      TokenType = "GREATER"
	TokenLess         TokenType = "LESS"
	TokenGreaterEqual TokenType = "GREATER_EQUAL"
	TokenLessEqual    TokenType = "LESS_EQUAL"
	TokenEqualEqual   TokenType = "EQUAL_EQUAL"
	TokenNotEqual     TokenType = "NOT_EQUAL"
	TokenAssign       TokenType = "ASSIGN"
	TokenColon        TokenType = "COLON"
	TokenRange        TokenType = "RANGE"
	TokenLeftParen    TokenType = "LEFT_PAREN"
	TokenRightParen   TokenType = "RIGHT_PAREN"
)

// Token records one unit of source code recognized by the lexer.
//
// Lexeme contains the exact source fragment consumed, while Line and Column
// point to its first character using one-based positions. Canonical contains
// the NFC-normalized name for TokenIdentifier and is empty for every other
// token. Later stages must use Canonical to compare identifiers and Lexeme when
// showing the student's original spelling in messages.
//
// Structural tokens NEWLINE, INDENT, DEDENT, and EOF have an empty Lexeme.
//
// For example, this code:
//
//	se verdadeiro:
//	    escreva "Olá"
//
// produces, in simplified form:
//
//	SE VERDADEIRO COLON NEWLINE INDENT ESCREVA STRING NEWLINE DEDENT EOF
//
// INDENT and DEDENT make whitespace-defined blocks explicit, allowing the
// parser to work without counting indentation again.
type Token struct {
	Type      TokenType
	Lexeme    string
	Canonical string
	Line      int
	Column    int
}

// keywords maps only the reserved words defined by the language. Lookup is case
// sensitive: "var" is TokenVar, but "Var" remains a regular identifier.
var keywords = map[string]TokenType{
	"var":        TokenVar,
	"numero":     TokenNumero,
	"texto":      TokenTexto,
	"logico":     TokenLogico,
	"verdadeiro": TokenVerdadeiro,
	"falso":      TokenFalso,
	"se":         TokenSe,
	"senao":      TokenSenao,
	"para":       TokenPara,
	"em":         TokenEm,
	"enquanto":   TokenEnquanto,
	"repita":     TokenRepita,
	"pare":       TokenPare,
	"leia":       TokenLeia,
	"escreva":    TokenEscreva,
	"escolha":    TokenEscolha,
	"caso":       TokenCaso,
	"outro":      TokenOutro,
	"funcao":     TokenFuncao,
	"como":       TokenComo,
	"retorne":    TokenRetorne,
	"e":          TokenE,
	"ou":         TokenOu,
	"nao":        TokenNao,
}

// identifierType distinguishes reserved words from student-defined names.
func identifierType(identifier string) TokenType {
	if tokenType, ok := keywords[identifier]; ok {
		return tokenType
	}
	return TokenIdentifier
}
