package language

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func Parse(tokens []Token) (*Program, []Diagnostic) {
	return NewParser(tokens).ParseProgram()
}

func TestParserAcceptsEmptyProgramAndFinalLineWithoutPhysicalBreak(t *testing.T) {
	empty := mustParseSource(t, "")
	if !empty.Valid || len(empty.Statements) != 0 {
		t.Fatalf("empty program = %#v, want valid program without statements", empty)
	}

	program := mustParseSource(t, "escreva 1")
	if !program.Valid || len(program.Statements) != 1 {
		t.Fatalf("program without final break = %#v", program)
	}
}

func TestParserParsesAllDeclarationForms(t *testing.T) {
	program := mustParseSource(t, strings.Join([]string{
		`var inferida = 10`,
		`var completa: numero = 20`,
		`var tipada: texto`,
		`var futura`,
	}, "\n"))

	if len(program.Statements) != 4 {
		t.Fatalf("statement count = %d, want 4", len(program.Statements))
	}

	inferred := requireStatement[*VariableDeclaration](t, program.Statements[0])
	if inferred.Type != nil || expressionShape(inferred.Initializer) != "10" {
		t.Fatalf("unexpected inferred declaration: %#v", inferred)
	}

	complete := requireStatement[*VariableDeclaration](t, program.Statements[1])
	if complete.Type == nil || complete.Type.Name != TypeNumber || expressionShape(complete.Initializer) != "20" {
		t.Fatalf("unexpected complete declaration: %#v", complete)
	}

	typed := requireStatement[*VariableDeclaration](t, program.Statements[2])
	if typed.Type == nil || typed.Type.Name != TypeText || typed.Initializer != nil {
		t.Fatalf("unexpected typed declaration: %#v", typed)
	}

	future := requireStatement[*VariableDeclaration](t, program.Statements[3])
	if future.Type != nil || future.Initializer != nil {
		t.Fatalf("unexpected declaration without optional parts: %#v", future)
	}
}

func TestParserPreservesNumericAndStringSourceText(t *testing.T) {
	program := mustParseSource(t, "escreva 123456789012345678901234567890.123456789\n"+
		`escreva "Olá, $nome: ${1 + 2}"`)

	number := requireExpression[*NumberLiteral](t,
		requireStatement[*ShowStatement](t, program.Statements[0]).Expression)
	if number.Raw != "123456789012345678901234567890.123456789" {
		t.Fatalf("numeric lexeme was changed: %q", number.Raw)
	}

	text := requireExpression[*StringLiteral](t,
		requireStatement[*ShowStatement](t, program.Statements[1]).Expression)
	if text.Raw != `"Olá, $nome: ${1 + 2}"` || text.Value != `Olá, $nome: ${1 + 2}` {
		t.Fatalf("string spelling/content were not preserved: %#v", text)
	}
}

func TestParserParsesAssignmentReadAndShow(t *testing.T) {
	program := mustParseSource(t, "idade = 20\nleia idade\nescreva (idade)")

	assignment := requireStatement[*Assignment](t, program.Statements[0])
	if assignment.Name != "idade" || expressionShape(assignment.Value) != "20" {
		t.Fatalf("unexpected assignment: %#v", assignment)
	}
	read := requireStatement[*ReadStatement](t, program.Statements[1])
	if read.Name != "idade" {
		t.Fatalf("unexpected read: %#v", read)
	}
	show := requireStatement[*ShowStatement](t, program.Statements[2])
	if expressionShape(show.Expression) != "(group idade)" {
		t.Fatalf("escreva parentheses were not parsed as grouping: %s", expressionShape(show.Expression))
	}
}

func TestParserUsesLexerCanonicalIdentifierIdentity(t *testing.T) {
	composed := "média"
	decomposed := "me\u0301dia"
	program := mustParseSource(t, "var "+composed+" = 1\n"+decomposed+" = "+composed+"\nleia "+decomposed)

	declaration := requireStatement[*VariableDeclaration](t, program.Statements[0])
	assignment := requireStatement[*Assignment](t, program.Statements[1])
	reference := requireExpression[*IdentifierExpression](t, assignment.Value)
	read := requireStatement[*ReadStatement](t, program.Statements[2])

	if declaration.Name != composed || assignment.Name != decomposed || read.Name != decomposed {
		t.Fatalf("original spellings were not preserved: %#v %#v %#v", declaration, assignment, read)
	}
	if declaration.CanonicalName != assignment.CanonicalName ||
		declaration.CanonicalName != reference.CanonicalName ||
		declaration.CanonicalName != read.CanonicalName {
		t.Fatalf("canonical identities differ: %q %q %q %q",
			declaration.CanonicalName,
			assignment.CanonicalName,
			reference.CanonicalName,
			read.CanonicalName,
		)
	}
}

func TestParserBuildsExpressionPrecedenceAndAssociativity(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{name: "product before sum", source: "2 + 3 * 4", want: "(+ 2 (* 3 4))"},
		{name: "group before product", source: "(2 + 3) * 4", want: "(* (group (+ 2 3)) 4)"},
		{name: "subtraction left associative", source: "10 - 3 - 2", want: "(- (- 10 3) 2)"},
		{name: "division left associative", source: "20 / 5 / 2", want: "(/ (/ 20 5) 2)"},
		{name: "recursive unary", source: "nao -+idade", want: "(nao (- (+ idade)))"},
		{
			name:   "not comparison and or",
			source: "nao idade >= 18 ou falso e verdadeiro",
			want:   "(ou (>= (nao idade) 18) (e falso verdadeiro))",
		},
		{
			name:   "parenthesized comparison negation",
			source: "nao (idade >= 18)",
			want:   "(nao (group (>= idade 18)))",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program := mustParseSource(t, "escreva "+test.source)
			show := requireStatement[*ShowStatement](t, program.Statements[0])
			if got := expressionShape(show.Expression); got != test.want {
				t.Fatalf("expression shape = %q, want %q", got, test.want)
			}
		})
	}
}

func TestParserPlacesAllComparatorsAtOneLevel(t *testing.T) {
	for _, operator := range []string{">", "<", ">=", "<=", "==", "!="} {
		t.Run(operator, func(t *testing.T) {
			program := mustParseSource(t, "escreva idade "+operator+" 18")
			show := requireStatement[*ShowStatement](t, program.Statements[0])
			want := fmt.Sprintf("(%s idade 18)", operator)
			if got := expressionShape(show.Expression); got != want {
				t.Fatalf("expression shape = %q, want %q", got, want)
			}
		})
	}
}

func TestParserRejectsChainedComparisons(t *testing.T) {
	program, diagnostics := parseSourceForTest(t, "escreva 1 < idade < 18")

	requireSingleDiagnosticContaining(t, diagnostics, "Comparações encadeadas")
	if !strings.Contains(diagnostics[0].Message, "1 < idade e idade < 18") ||
		strings.Contains(diagnostics[0].Message, "parênteses") {
		t.Fatalf("misleading chained-comparison advice: %q", diagnostics[0].Message)
	}
	if program.Valid {
		t.Fatal("program with chained comparison was marked valid")
	}
	if diagnostics[0].Line != 1 || diagnostics[0].Column != 19 {
		t.Fatalf("diagnostic position = %d:%d, want 1:19", diagnostics[0].Line, diagnostics[0].Column)
	}
	show := requireStatement[*ShowStatement](t, program.Statements[0])
	if got := expressionShape(show.Expression); got != "(< 1 idade)" {
		t.Fatalf("partial comparison shape = %q, want first comparison only", got)
	}
}

func TestParserParsesNestedDecisionsAndAssociatesElseWithNearestIf(t *testing.T) {
	source := strings.Join([]string{
		"se verdadeiro:",
		"    se falso:",
		`        escreva "interno"`,
		"    senao:",
		`        escreva "alternativo"`,
		"senao se falso:",
		`    escreva "um"`,
		"senao se verdadeiro:",
		`    escreva "dois"`,
		"senao:",
		`    escreva "final"`,
	}, "\n")
	program := mustParseSource(t, source)
	outer := requireStatement[*IfStatement](t, program.Statements[0])

	inner := requireStatement[*IfStatement](t, outer.Then.Statements[0])
	if inner.Else == nil || len(inner.ElseIfs) != 0 {
		t.Fatalf("inner senao was not attached to inner se: %#v", inner)
	}
	if len(outer.ElseIfs) != 2 || outer.Else == nil {
		t.Fatalf("outer alternatives = %d and else=%v, want two senao se and senao",
			len(outer.ElseIfs), outer.Else != nil)
	}
	wantPositions := []SourcePosition{
		{Line: 1, Column: 1},
		{Line: 2, Column: 5},
		{Line: 4, Column: 5},
		{Line: 6, Column: 1},
		{Line: 8, Column: 1},
		{Line: 10, Column: 1},
	}
	gotPositions := []SourcePosition{
		outer.Position,
		inner.Position,
		inner.ElsePosition,
		outer.ElseIfs[0].Position,
		outer.ElseIfs[1].Position,
		outer.ElsePosition,
	}
	if !reflect.DeepEqual(gotPositions, wantPositions) {
		t.Fatalf("decision keyword positions = %#v, want %#v", gotPositions, wantPositions)
	}
}

func TestParserParsesForWhileRepeatAndBreak(t *testing.T) {
	source := strings.Join([]string{
		"para i em 1..3:",
		"    pare",
		"para j em 3..1:",
		"    escreva j",
		"enquanto verdadeiro:",
		"    repita:",
		"        enquanto falso:",
		"            pare",
		"    enquanto falso",
	}, "\n")
	program := mustParseSource(t, source)

	increasing := requireStatement[*ForStatement](t, program.Statements[0])
	if increasing.Iterator != "i" || expressionShape(increasing.Start) != "1" || expressionShape(increasing.End) != "3" {
		t.Fatalf("unexpected increasing range: %#v", increasing)
	}
	requireStatement[*BreakStatement](t, increasing.Body.Statements[0])

	decreasing := requireStatement[*ForStatement](t, program.Statements[1])
	if expressionShape(decreasing.Start) != "3" || expressionShape(decreasing.End) != "1" {
		t.Fatalf("unexpected decreasing range: %#v", decreasing)
	}

	outerWhile := requireStatement[*WhileStatement](t, program.Statements[2])
	repeat := requireStatement[*RepeatStatement](t, outerWhile.Body.Statements[0])
	innerWhile := requireStatement[*WhileStatement](t, repeat.Body.Statements[0])
	requireStatement[*BreakStatement](t, innerWhile.Body.Statements[0])
	if expressionShape(repeat.Condition) != "falso" {
		t.Fatalf("repeat condition = %s, want falso", expressionShape(repeat.Condition))
	}
}

func TestParserRecognizesBreakWithoutDoingSemanticValidation(t *testing.T) {
	program := mustParseSource(t, "pare")
	requireStatement[*BreakStatement](t, program.Statements[0])
}

func TestParserLeavesTypeCompatibilityForSemanticAnalysis(t *testing.T) {
	program := mustParseSource(t, `escreva 1 + "texto"`)
	show := requireStatement[*ShowStatement](t, program.Statements[0])
	if got := expressionShape(show.Expression); got != `(+ 1 "texto")` {
		t.Fatalf("syntactically valid mixed-type expression = %q", got)
	}
}

func TestParserRestrictsRangeToForHeader(t *testing.T) {
	program, diagnostics := parseSourceForTest(t, "escreva 1..3")
	requireSingleDiagnosticContaining(t, diagnostics, "após o comando")
	if program.Valid {
		t.Fatal("range outside para was marked valid")
	}
}

func TestParserReportsMissingDelimitersAndIncompleteExpressions(t *testing.T) {
	tests := []struct {
		name        string
		source      string
		messagePart string
	}{
		{name: "missing close parenthesis", source: "escreva (2 + 3", messagePart: "fechar a expressão"},
		{name: "empty grouping", source: "escreva ()", messagePart: "incompleta"},
		{name: "missing right operand", source: "escreva 2 +", messagePart: "operando à direita"},
		{name: "missing declaration initializer", source: "var idade =", messagePart: "expressão após '='"},
		{name: "missing assignment operator", source: "idade 10", messagePart: "'='"},
		{name: "missing block colon", source: "se verdadeiro\n    escreva 1", messagePart: "':'"},
		{name: "missing indented block", source: "se verdadeiro:\nescreva 1", messagePart: "bloco indentado"},
		{name: "empty block", source: "se verdadeiro:\n    # sem comandos\nescreva 1", messagePart: "bloco indentado"},
		{name: "repeat colon after condition", source: "repita:\n    pare\nenquanto falso:", messagePart: "após o comando"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, diagnostics := parseSourceForTest(t, test.source)
			if len(diagnostics) == 0 {
				t.Fatal("expected at least one diagnostic")
			}
			if !diagnosticsContain(diagnostics, test.messagePart) {
				t.Fatalf("diagnostics %#v do not contain %q", diagnostics, test.messagePart)
			}
			if program.Valid {
				t.Fatal("program with diagnostics was marked valid")
			}
		})
	}
}

func TestParserRecoveryPreservesFollowingTopLevelCommand(t *testing.T) {
	program, diagnostics := parseSourceForTest(t, "var = 1\nescreva \"continua\"")

	requireSingleDiagnosticContaining(t, diagnostics, "nome de variável")
	if program.Valid {
		t.Fatal("partial program was marked valid")
	}
	if len(program.Statements) != 1 {
		t.Fatalf("statement count after recovery = %d, want 1", len(program.Statements))
	}
	show := requireStatement[*ShowStatement](t, program.Statements[0])
	assertSourcePosition(t, show.Position, 2, 1)
}

func TestParserRecoveryDoesNotConsumeCallersDedent(t *testing.T) {
	source := strings.Join([]string{
		"se verdadeiro:",
		"    var = 1",
		`escreva "depois"`,
	}, "\n")
	program, diagnostics := parseSourceForTest(t, source)

	requireSingleDiagnosticContaining(t, diagnostics, "nome de variável")
	if len(program.Statements) != 2 {
		t.Fatalf("top-level statement count = %d, want 2", len(program.Statements))
	}
	decision := requireStatement[*IfStatement](t, program.Statements[0])
	if len(decision.Then.Statements) != 0 {
		t.Fatalf("invalid block command should not produce a node: %#v", decision.Then.Statements)
	}
	show := requireStatement[*ShowStatement](t, program.Statements[1])
	assertSourcePosition(t, show.Position, 3, 1)
}

func TestParserReportsUnexpectedBlockStartOnceAndPreservesDedent(t *testing.T) {
	source := strings.Join([]string{
		"se verdadeiro:",
		"    42",
		`escreva "depois"`,
	}, "\n")
	program, diagnostics := parseSourceForTest(t, source)

	requireSingleDiagnosticContaining(t, diagnostics, `trecho "42"`)
	if program.Valid {
		t.Fatal("program with an invalid token inside a block was marked valid")
	}
	if len(program.Statements) != 2 {
		t.Fatalf("top-level statement count = %d, want 2", len(program.Statements))
	}
	decision := requireStatement[*IfStatement](t, program.Statements[0])
	if len(decision.Then.Statements) != 0 {
		t.Fatalf("invalid block command should not produce a node: %#v", decision.Then.Statements)
	}
	show := requireStatement[*ShowStatement](t, program.Statements[1])
	assertSourcePosition(t, show.Position, 3, 1)
}

func TestParserRecoversOneUnexpectedIndentationRegion(t *testing.T) {
	program, diagnostics := parseSourceForTest(t, "    escreva 1\nescreva 2")

	requireSingleDiagnosticContaining(t, diagnostics, "indentação não era esperada")
	if len(program.Statements) != 1 {
		t.Fatalf("top-level statement count = %d, want recovered trailing command", len(program.Statements))
	}
	show := requireStatement[*ShowStatement](t, program.Statements[0])
	if expressionShape(show.Expression) != "2" {
		t.Fatalf("unexpected recovered command: %#v", show)
	}
}

func TestParserUsesLoopsForLongCommandAndOperatorContinuations(t *testing.T) {
	const count = 2000
	expression := "escreva 1" + strings.Repeat(" + 1", count)
	commands := strings.Repeat("pare\n", count)
	program := mustParseSource(t, expression+"\n"+commands)

	if len(program.Statements) != count+1 {
		t.Fatalf("statement count = %d, want %d", len(program.Statements), count+1)
	}
	show := requireStatement[*ShowStatement](t, program.Statements[0])
	node := show.Expression
	for index := 0; index < count; index++ {
		binary, ok := node.(*BinaryExpression)
		if !ok || binary.Operator.Type != TokenPlus {
			t.Fatalf("left-associated operator %d has node %T", index, node)
		}
		node = binary.Left
	}
	if expressionShape(node) != "1" {
		t.Fatalf("leftmost operand = %s, want 1", expressionShape(node))
	}
}

func TestParserReportsStructuralTokensByType(t *testing.T) {
	tokens := []Token{
		{Type: TokenVar, Lexeme: "var", Line: 1, Column: 1},
		{Type: TokenNewline, Line: 1, Column: 4},
		{Type: TokenEOF, Line: 2, Column: 1},
	}
	_, diagnostics := Parse(tokens)
	requireSingleDiagnosticContaining(t, diagnostics, "fim da linha")
	if diagnostics[0].Line != 1 || diagnostics[0].Column != 4 {
		t.Fatalf("diagnostic position = %d:%d, want 1:4", diagnostics[0].Line, diagnostics[0].Column)
	}
	if strings.Contains(diagnostics[0].Message, `""`) {
		t.Fatalf("structural token was described by empty lexeme: %q", diagnostics[0].Message)
	}
}

func TestParserPropagatesMissingOperandsAndRecovers(t *testing.T) {
	for _, operator := range []string{"+", "-", "*", "/", "==", "<", "e", "ou"} {
		for _, expression := range []string{
			"() " + operator + " 1",
			"1 " + operator + " ()",
			"(2 + (() " + operator + " 1)) * 3",
			"nao () " + operator + " verdadeiro",
		} {
			t.Run(expression, func(t *testing.T) {
				program, diagnostics := parseSourceForTest(t, "escreva "+expression+"\nescreva \"Depois do erro\"")
				requireSingleDiagnosticContaining(t, diagnostics, "incompleta")
				if program.Valid || len(program.Statements) != 2 {
					t.Fatalf("expected invalid program with recovered command: %#v", program)
				}
				broken := requireStatement[*ShowStatement](t, program.Statements[0])
				if broken.Expression != nil {
					t.Fatalf("failed expression must propagate nil, got %s", expressionShape(broken.Expression))
				}
				after := requireStatement[*ShowStatement](t, program.Statements[1])
				if expressionShape(after.Expression) != `"Depois do erro"` {
					t.Fatalf("lost following command: %#v", after)
				}
			})
		}
	}
}

func TestParserPropagatesFailuresThroughNestedExpressions(t *testing.T) {
	for _, expression := range []string{
		"1 * () + 2", "1 + () < 2", "1 == () e falso",
		"verdadeiro e () ou falso", "(1 + ) * 3", "(1 + 2",
		"-()", "nao", "1 +", "1 *", "1 ==", "verdadeiro e", "falso ou",
		"(() + (2 * (3 + 4))) + 5", "(1 + (() * (2 + 3)))",
	} {
		t.Run(expression, func(t *testing.T) {
			program, diagnostics := parseSourceForTest(t, "escreva "+expression+"\nescreva 99")
			if len(diagnostics) != 1 || program.Valid || len(program.Statements) != 2 {
				t.Fatalf("unexpected recovery: program=%#v, diagnostics=%#v", program, diagnostics)
			}
			broken := requireStatement[*ShowStatement](t, program.Statements[0])
			if broken.Expression != nil {
				t.Fatalf("failed expression retained as %s", expressionShape(broken.Expression))
			}
			after := requireStatement[*ShowStatement](t, program.Statements[1])
			if expressionShape(after.Expression) != "99" {
				t.Fatalf("lost following command: %#v", after)
			}
		})
	}
}

func TestParserRecoversExpressionFailuresInsideBlocks(t *testing.T) {
	for _, expression := range []string{"() + 1", "() * 2", "() == 2", "() e verdadeiro", "() ou falso", "(1 + (() * 2))"} {
		t.Run(expression, func(t *testing.T) {
			program, diagnostics := parseSourceForTest(t, "se verdadeiro:\n"+
				"    se falso:\n        escreva "+expression+"\n"+
				"    escreva 10\nsenao:\n    escreva 20\nescreva 30")
			requireSingleDiagnosticContaining(t, diagnostics, "incompleta")
			if program.Valid || len(program.Statements) != 2 {
				t.Fatalf("unexpected partial program: %#v", program)
			}
			outer := requireStatement[*IfStatement](t, program.Statements[0])
			if len(outer.Then.Statements) != 2 || outer.Else == nil || len(outer.Else.Statements) != 1 {
				t.Fatalf("lost block boundaries or else: %#v", outer)
			}
			inner := requireStatement[*IfStatement](t, outer.Then.Statements[0])
			broken := requireStatement[*ShowStatement](t, inner.Then.Statements[0])
			if broken.Expression != nil {
				t.Fatalf("failed expression retained as %s", expressionShape(broken.Expression))
			}
			for index, statement := range []Statement{outer.Then.Statements[1], outer.Else.Statements[0], program.Statements[1]} {
				show := requireStatement[*ShowStatement](t, statement)
				if expressionShape(show.Expression) != fmt.Sprint((index+1)*10) {
					t.Fatalf("recovered command %d = %#v", index, show)
				}
			}
		})
	}
}

func TestExpressionRecoveryLeavesDelimitersForCallers(t *testing.T) {
	for _, boundary := range []TokenType{TokenNewline, TokenDedent, TokenEOF, TokenRightParen, TokenColon, TokenRange} {
		t.Run(string(boundary), func(t *testing.T) {
			tokens, diagnostics := Lex("() + (1 * 2)")
			assertNoDiagnostics(t, diagnostics)
			// Use explicit boundaries to also exercise streams missing NEWLINE.
			tokens = append(tokens[:len(tokens)-2], Token{Type: boundary, Line: 1, Column: 13})
			parser := NewParser(tokens)
			if expression := parser.parseExpression(); expression != nil {
				t.Fatalf("failed expression = %s, want nil", expressionShape(expression))
			}
			requireSingleDiagnosticContaining(t, parser.diagnostics, "incompleta")
			if parser.peek().Type != boundary {
				t.Fatalf("consumed caller boundary %s; now at %s", boundary, parser.peek().Type)
			}
		})
	}
}

func TestParserRecoversExpressionFailuresInHeaders(t *testing.T) {
	for _, source := range []string{
		"se () + 1:\n    pare",
		"enquanto () e verdadeiro:\n    pare",
		"para i em () + 1..3:\n    pare",
		"para i em 1..() * 2:\n    pare",
		"repita:\n    pare\nenquanto () ou falso",
	} {
		t.Run(source, func(t *testing.T) {
			program, diagnostics := parseSourceForTest(t, source+"\nescreva 99")
			requireSingleDiagnosticContaining(t, diagnostics, "incompleta")
			if program.Valid || len(program.Statements) != 2 {
				t.Fatalf("unexpected header recovery: %#v", program)
			}
			after := requireStatement[*ShowStatement](t, program.Statements[1])
			if expressionShape(after.Expression) != "99" {
				t.Fatalf("lost following command: %#v", after)
			}
		})
	}
}

func TestProgramValidOnlyReportsParserDiagnostics(t *testing.T) {
	tokens, lexicalDiagnostics := Lex("escreva 1 @")
	if len(lexicalDiagnostics) == 0 {
		t.Fatal("expected a lexical error")
	}
	program, diagnostics := Parse(tokens)
	assertNoDiagnostics(t, diagnostics)
	if !program.Valid {
		t.Fatal("Valid must reflect only diagnostics from the parser")
	}
	// Types remain the responsibility of a future semantic stage.
	for _, expression := range []string{"1 < idade e idade < 18", "(1 < idade) < 18"} {
		mustParseSource(t, "escreva "+expression)
	}
}

func TestParserDelegatesContinuationValidationToCallers(t *testing.T) {
	tests := []struct {
		source  string
		message string
	}{
		{"escreva 1 2", "após o comando"},
		{"escreva 1 * 2 3", "após o comando"},
		{"escreva 1 + 2 3", "após o comando"},
		{"escreva 1 < 2 3", "após o comando"},
		{"escreva verdadeiro e falso 3", "após o comando"},
		{"escreva verdadeiro ou falso 3", "após o comando"},
		{"escreva 1..3", "após o comando"},
		{"escreva 1:", "após o comando"},
		{"escreva 1)", "após o comando"},
		{"escreva (1 2)", "fechar a expressão"},
		{"escreva (1..2)", "fechar a expressão"},
		{"var x numero", "após o comando"},
		{"var x: numero 1", "após o comando"},
		{"se verdadeiro 1:\n    pare", "':'"},
		{"enquanto verdadeiro 1:\n    pare", "':'"},
		{"para i em 1..2 3:\n    pare", "':'"},
		{"repita:\n    pare\nenquanto falso 1", "após o comando"},
		{"se verdadeiro:\n    pare\n42", "início desta linha"},
	}
	for _, test := range tests {
		t.Run(test.source, func(t *testing.T) {
			program, diagnostics := parseSourceForTest(t, test.source+"\nescreva 99")
			requireSingleDiagnosticContaining(t, diagnostics, test.message)
			if program.Valid {
				t.Fatal("unexpected continuation was silently accepted")
			}
			after := requireStatement[*ShowStatement](t, program.Statements[len(program.Statements)-1])
			if expressionShape(after.Expression) != "99" {
				t.Fatalf("lost following command: %#v", after)
			}
		})
	}
}

func parseSourceForTest(t *testing.T, source string) (*Program, []Diagnostic) {
	t.Helper()
	tokens, lexerDiagnostics := Lex(source)
	assertNoDiagnostics(t, lexerDiagnostics)
	return Parse(tokens)
}

func mustParseSource(t *testing.T, source string) *Program {
	t.Helper()
	program, diagnostics := parseSourceForTest(t, source)
	assertNoDiagnostics(t, diagnostics)
	if !program.Valid {
		t.Fatal("program without diagnostics was marked invalid")
	}
	return program
}

func requireStatement[T Statement](t *testing.T, statement Statement) T {
	t.Helper()
	node, ok := statement.(T)
	if !ok {
		t.Fatalf("statement has type %T", statement)
	}
	return node
}

func requireExpression[T Expression](t *testing.T, expression Expression) T {
	t.Helper()
	node, ok := expression.(T)
	if !ok {
		t.Fatalf("expression has type %T", expression)
	}
	return node
}

func requireSingleDiagnosticContaining(t *testing.T, diagnostics []Diagnostic, part string) {
	t.Helper()
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostic count = %d, want 1: %#v", len(diagnostics), diagnostics)
	}
	if !strings.Contains(diagnostics[0].Message, part) {
		t.Fatalf("diagnostic %q does not contain %q", diagnostics[0].Message, part)
	}
	if diagnostics[0].Line < 1 || diagnostics[0].Column < 1 {
		t.Fatalf("diagnostic has invalid position: %#v", diagnostics[0])
	}
}

func diagnosticsContain(diagnostics []Diagnostic, part string) bool {
	for _, diagnostic := range diagnostics {
		if strings.Contains(diagnostic.Message, part) {
			return true
		}
	}
	return false
}

func assertSourcePosition(t *testing.T, position SourcePosition, line, column int) {
	t.Helper()
	if position.Line != line || position.Column != column {
		t.Fatalf("position = %d:%d, want %d:%d", position.Line, position.Column, line, column)
	}
}

func expressionShape(expression Expression) string {
	switch node := expression.(type) {
	case *NumberLiteral:
		return node.Raw
	case *StringLiteral:
		return node.Raw
	case *BooleanLiteral:
		if node.Value {
			return "verdadeiro"
		}
		return "falso"
	case *IdentifierExpression:
		return node.Name
	case *UnaryExpression:
		return fmt.Sprintf("(%s %s)", node.Operator.Lexeme, expressionShape(node.Operand))
	case *BinaryExpression:
		return fmt.Sprintf(
			"(%s %s %s)",
			node.Operator.Lexeme,
			expressionShape(node.Left),
			expressionShape(node.Right),
		)
	case *GroupingExpression:
		return fmt.Sprintf("(group %s)", expressionShape(node.Expression))
	case nil:
		return "<nil>"
	default:
		return fmt.Sprintf("<unknown %T>", expression)
	}
}
