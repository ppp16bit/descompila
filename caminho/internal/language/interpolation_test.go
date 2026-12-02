package language

import (
	"strings"
	"testing"
)

func TestParserStructuresPlainAndInterpolatedStrings(t *testing.T) {
	t.Run("plain string", func(t *testing.T) {
		literal := stringLiteralFromSource(t, `escreva "texto simples"`)
		if literal.Raw != `"texto simples"` || literal.Value != "texto simples" {
			t.Fatalf("string source was not preserved: %#v", literal)
		}
		if len(literal.Parts) != 1 {
			t.Fatalf("part count = %d, want 1: %#v", len(literal.Parts), literal.Parts)
		}
		text := requireStringPart[*StringTextPart](t, literal.Parts[0])
		if text.Value != "texto simples" {
			t.Fatalf("text part = %q, want %q", text.Value, "texto simples")
		}
	})

	t.Run("short identifier", func(t *testing.T) {
		literal := stringLiteralFromSource(t, `escreva "Olá, $nome"`)
		if len(literal.Parts) != 2 {
			t.Fatalf("part count = %d, want 2: %#v", len(literal.Parts), literal.Parts)
		}
		text := requireStringPart[*StringTextPart](t, literal.Parts[0])
		reference := requireStringPart[*StringIdentifierPart](t, literal.Parts[1])
		if text.Value != "Olá, " || reference.Raw != "$nome" ||
			reference.Name != "nome" || reference.CanonicalName != "nome" {
			t.Fatalf("unexpected interpolation structure: %#v %#v", text, reference)
		}
	})

	t.Run("multiple parts", func(t *testing.T) {
		literal := stringLiteralFromSource(t, `escreva "$nome tem ${idade + 1} anos e ativo=$ativo"`)
		if len(literal.Parts) != 5 {
			t.Fatalf("part count = %d, want 5: %#v", len(literal.Parts), literal.Parts)
		}
		first := requireStringPart[*StringIdentifierPart](t, literal.Parts[0])
		middle := requireStringPart[*StringExpressionPart](t, literal.Parts[2])
		last := requireStringPart[*StringIdentifierPart](t, literal.Parts[4])
		if first.Name != "nome" || middle.Raw != "${idade + 1}" || last.Name != "ativo" {
			t.Fatalf("unexpected interpolation parts: %#v %#v %#v", first, middle, last)
		}
		if got := expressionShape(middle.Expression); got != "(+ idade 1)" {
			t.Fatalf("embedded expression shape = %q, want %q", got, "(+ idade 1)")
		}
	})
}

func TestParserUsesRegularExpressionGrammarInsideInterpolation(t *testing.T) {
	literal := stringLiteralFromSource(t, `escreva "Resultado: ${(2 + 3) * 4 == 20 e nao falso}"`)
	if len(literal.Parts) != 2 {
		t.Fatalf("part count = %d, want 2: %#v", len(literal.Parts), literal.Parts)
	}
	interpolation := requireStringPart[*StringExpressionPart](t, literal.Parts[1])
	want := `(e (== (* (group (+ 2 3)) 4) 20) (nao falso))`
	if got := expressionShape(interpolation.Expression); got != want {
		t.Fatalf("embedded expression shape = %q, want %q", got, want)
	}
}

func TestParserRequiresCompleteInterpolationExpression(t *testing.T) {
	tests := []struct {
		name       string
		source     string
		message    string
		wantColumn int
	}{
		{
			name:       "empty expression",
			source:     `escreva "${}"`,
			message:    "Escreva um valor ou cálculo entre ${ e }",
			wantColumn: 12,
		},
		{
			name:       "missing closing brace",
			source:     `escreva "${1 + 2"`,
			message:    "Falta } para fechar",
			wantColumn: 10,
		},
		{
			name:       "extra token",
			source:     `escreva "${1 2}"`,
			message:    "depois do cálculo entre ${ e }",
			wantColumn: 14,
		},
		{
			name:       "declaration is not an expression",
			source:     `escreva "${var valor}"`,
			message:    "cálculo válido entre ${ e }",
			wantColumn: 12,
		},
		{
			name:       "command is not an expression",
			source:     `escreva "${leia valor}"`,
			message:    "cálculo válido entre ${ e }",
			wantColumn: 12,
		},
		{
			name:       "nested interpolation",
			source:     `escreva "${1 + ${2}}"`,
			message:    "aninhadas",
			wantColumn: 16,
		},
		{
			name:       "reserved word in short interpolation",
			source:     `escreva "$se"`,
			message:    "palavra reservada",
			wantColumn: 11,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, diagnostics := parseSourceForTest(t, test.source)
			requireSingleDiagnosticContaining(t, diagnostics, test.message)
			if program.Valid {
				t.Fatal("program with invalid interpolation was marked valid")
			}
			if diagnostics[0].Line != 1 || diagnostics[0].Column != test.wantColumn {
				t.Fatalf(
					"diagnostic position = %d:%d, want 1:%d: %#v",
					diagnostics[0].Line,
					diagnostics[0].Column,
					test.wantColumn,
					diagnostics,
				)
			}
		})
	}
}

func TestParserRejectsCommentsInsideInterpolation(t *testing.T) {
	tests := []struct {
		name       string
		source     string
		wantColumn int
	}{
		{
			name:       "after expression",
			source:     `escreva "${1 # comentario}"`,
			wantColumn: 14,
		},
		{
			name:       "at expression start",
			source:     `escreva "${# comentario}"`,
			wantColumn: 12,
		},
		{
			name:       "before nested interpolation attempt",
			source:     `escreva "${1 # ${2}}"`,
			wantColumn: 14,
		},
		{
			name:       "after Unicode characters",
			source:     `escreva "á😀 ${1 # comentário}"`,
			wantColumn: 17,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, diagnostics := parseSourceForTest(t, test.source)
			requireSingleDiagnosticContaining(t, diagnostics, "Coloque o comentário fora")
			if program.Valid {
				t.Fatal("program with a comment inside interpolation was marked valid")
			}
			if diagnostics[0].Line != 1 || diagnostics[0].Column != test.wantColumn {
				t.Fatalf(
					"diagnostic position = %d:%d, want 1:%d: %#v",
					diagnostics[0].Line,
					diagnostics[0].Column,
					test.wantColumn,
					diagnostics,
				)
			}

			show := requireStatement[*ShowStatement](t, program.Statements[0])
			literal := requireExpression[*StringLiteral](t, show.Expression)
			if literal.Raw != test.source[len("escreva "):] || literal.Value != test.source[len(`escreva "`):len(test.source)-1] {
				t.Fatalf("invalid interpolation changed the original string: %#v", literal)
			}
		})
	}
}

func TestParserKeepsHashLiteralOutsideInterpolation(t *testing.T) {
	source := `escreva "Número #1; ${1 + 2}; # fim"`
	literal := stringLiteralFromSource(t, source)
	if literal.Raw != `"Número #1; ${1 + 2}; # fim"` || literal.Value != `Número #1; ${1 + 2}; # fim` {
		t.Fatalf("literal hash or original string was not preserved: %#v", literal)
	}
	if len(literal.Parts) != 3 {
		t.Fatalf("string parts = %d, want 3: %#v", len(literal.Parts), literal.Parts)
	}
	if first := requireStringPart[*StringTextPart](t, literal.Parts[0]); first.Value != "Número #1; " {
		t.Fatalf("first literal part = %q", first.Value)
	}
	if last := requireStringPart[*StringTextPart](t, literal.Parts[2]); last.Value != "; # fim" {
		t.Fatalf("last literal part = %q", last.Value)
	}
}

func TestParserKeepsNormalCommentsOutsideStrings(t *testing.T) {
	program := mustParseSource(t, strings.Join([]string{
		"# Comentário normal",
		`escreva "${1 + 2}" # Comentário após o comando`,
	}, "\n"))
	if len(program.Statements) != 1 {
		t.Fatalf("statement count = %d, want 1: %#v", len(program.Statements), program.Statements)
	}
	show := requireStatement[*ShowStatement](t, program.Statements[0])
	literal := requireExpression[*StringLiteral](t, show.Expression)
	interpolation := requireStringPart[*StringExpressionPart](t, literal.Parts[0])
	if got := expressionShape(interpolation.Expression); got != "(+ 1 2)" {
		t.Fatalf("interpolation after normal comments = %q, want %q", got, "(+ 1 2)")
	}
}

func TestParserContinuesAfterCommentedInterpolation(t *testing.T) {
	source := `escreva "${1 + 2} meio ${3 # comentario} fim ${4 + 5}"`
	program, diagnostics := parseSourceForTest(t, source)
	requireSingleDiagnosticContaining(t, diagnostics, "Coloque o comentário fora")
	if program.Valid {
		t.Fatal("program with one invalid interpolation was marked valid")
	}
	if diagnostics[0].Line != 1 || diagnostics[0].Column != 28 {
		t.Fatalf("diagnostic position = %d:%d, want 1:28", diagnostics[0].Line, diagnostics[0].Column)
	}

	show := requireStatement[*ShowStatement](t, program.Statements[0])
	literal := requireExpression[*StringLiteral](t, show.Expression)
	var expressions []*StringExpressionPart
	for _, part := range literal.Parts {
		if expression, ok := part.(*StringExpressionPart); ok {
			expressions = append(expressions, expression)
		}
	}
	if len(expressions) != 3 {
		t.Fatalf("expression interpolation count = %d, want 3: %#v", len(expressions), literal.Parts)
	}
	if got := expressionShape(expressions[0].Expression); got != "(+ 1 2)" {
		t.Fatalf("first interpolation = %q", got)
	}
	if expressions[1].Expression != nil {
		t.Fatalf("commented interpolation unexpectedly has an expression: %#v", expressions[1])
	}
	if got := expressionShape(expressions[2].Expression); got != "(+ 4 5)" {
		t.Fatalf("last interpolation = %q", got)
	}
}

func TestParserCommentedInterpolationRecoveryPreservesDedent(t *testing.T) {
	program, diagnostics := parseSourceForTest(t, strings.Join([]string{
		"se verdadeiro:",
		`    escreva "${1 # comentario}"`,
		`escreva "Depois do bloco"`,
	}, "\n"))
	requireSingleDiagnosticContaining(t, diagnostics, "Coloque o comentário fora")
	if program.Valid {
		t.Fatal("program with invalid block interpolation was marked valid")
	}
	if diagnostics[0].Line != 2 || diagnostics[0].Column != 18 {
		t.Fatalf("diagnostic position = %d:%d, want 2:18", diagnostics[0].Line, diagnostics[0].Column)
	}
	if len(program.Statements) != 2 {
		t.Fatalf("statement count = %d, want 2: %#v", len(program.Statements), program.Statements)
	}
	decision := requireStatement[*IfStatement](t, program.Statements[0])
	if len(decision.Then.Statements) != 1 {
		t.Fatalf("block statement count = %d, want 1", len(decision.Then.Statements))
	}
	show := requireStatement[*ShowStatement](t, program.Statements[1])
	literal := requireExpression[*StringLiteral](t, show.Expression)
	if literal.Value != "Depois do bloco" {
		t.Fatalf("following command was not preserved: %#v", literal)
	}
}

func TestParserInterpolationRecoveryPreservesFollowingCommands(t *testing.T) {
	program, diagnostics := parseSourceForTest(t, strings.Join([]string{
		`escreva "${}"`,
		`escreva "Depois do erro"`,
	}, "\n"))
	requireSingleDiagnosticContaining(t, diagnostics, "Escreva um valor ou cálculo entre ${ e }")
	if program.Valid {
		t.Fatal("program with invalid interpolation was marked valid")
	}
	if len(program.Statements) != 2 {
		t.Fatalf("statement count = %d, want 2: %#v", len(program.Statements), program.Statements)
	}
	show := requireStatement[*ShowStatement](t, program.Statements[1])
	literal := requireExpression[*StringLiteral](t, show.Expression)
	if literal.Value != "Depois do erro" {
		t.Fatalf("recovered string = %q, want following command", literal.Value)
	}
}

func TestParserInterpolationRecoveryPreservesDedent(t *testing.T) {
	program, diagnostics := parseSourceForTest(t, strings.Join([]string{
		"se verdadeiro:",
		`    escreva "${}"`,
		`escreva "Depois do bloco"`,
	}, "\n"))
	requireSingleDiagnosticContaining(t, diagnostics, "Escreva um valor ou cálculo entre ${ e }")
	if program.Valid {
		t.Fatal("program with invalid block interpolation was marked valid")
	}
	if len(program.Statements) != 2 {
		t.Fatalf("statement count = %d, want 2: %#v", len(program.Statements), program.Statements)
	}
	decision := requireStatement[*IfStatement](t, program.Statements[0])
	if len(decision.Then.Statements) != 1 {
		t.Fatalf("block statement count = %d, want 1", len(decision.Then.Statements))
	}
	show := requireStatement[*ShowStatement](t, program.Statements[1])
	literal := requireExpression[*StringLiteral](t, show.Expression)
	if literal.Value != "Depois do bloco" {
		t.Fatalf("following command was not preserved: %#v", literal)
	}
}

func TestIntegratedInterpolationInvalidUTF8Diagnostics(t *testing.T) {
	invalid := string([]byte{0xff})

	t.Run("single occurrence after Unicode", func(t *testing.T) {
		source := `escreva "á😀 ${1 + ` + invalid + `}"`
		program, lexical, syntactic := parseSourceWithLexicalDiagnostics(t, source)
		combined := appendDiagnostics(lexical, syntactic)

		assertDiagnosticPositionsContaining(t, combined, "UTF-8", []SourcePosition{{Line: 1, Column: 19}})
		if len(combined) != 1 {
			t.Fatalf("combined diagnostic count = %d, want 1: %#v", len(combined), combined)
		}
		if !program.Valid {
			t.Fatal("Program.Valid must continue to reflect only parser diagnostics")
		}
	})

	t.Run("distinct occurrences", func(t *testing.T) {
		source := `escreva "${` + invalid + ` + ` + invalid + `}"`
		_, lexical, syntactic := parseSourceWithLexicalDiagnostics(t, source)
		combined := appendDiagnostics(lexical, syntactic)

		assertDiagnosticPositionsContaining(t, combined, "UTF-8", []SourcePosition{
			{Line: 1, Column: 12},
			{Line: 1, Column: 16},
		})
		if len(combined) != 2 {
			t.Fatalf("combined diagnostic count = %d, want 2: %#v", len(combined), combined)
		}
	})

	t.Run("exclusive inner lexical error remains", func(t *testing.T) {
		source := `escreva "${1 @ ` + invalid + `}"`
		_, lexical, syntactic := parseSourceWithLexicalDiagnostics(t, source)
		combined := appendDiagnostics(lexical, syntactic)

		assertDiagnosticPositionsContaining(t, combined, "UTF-8", []SourcePosition{{Line: 1, Column: 16}})
		assertDiagnosticPositionsContaining(t, combined, "não é reconhecido", []SourcePosition{{Line: 1, Column: 14}})
		if len(combined) != 2 {
			t.Fatalf("combined diagnostic count = %d, want 2: %#v", len(combined), combined)
		}
	})

	t.Run("block recovery preserves DEDENT and following command", func(t *testing.T) {
		source := "se verdadeiro:\n" +
			`    escreva "${1 + ` + invalid + `}"` + "\n" +
			`escreva "Depois do bloco"`
		program, lexical, syntactic := parseSourceWithLexicalDiagnostics(t, source)
		combined := appendDiagnostics(lexical, syntactic)

		assertDiagnosticPositionsContaining(t, combined, "UTF-8", []SourcePosition{{Line: 2, Column: 20}})
		if len(combined) != 1 {
			t.Fatalf("combined diagnostic count = %d, want 1: %#v", len(combined), combined)
		}
		if len(program.Statements) != 2 {
			t.Fatalf("statement count = %d, want 2: %#v", len(program.Statements), program.Statements)
		}
		decision := requireStatement[*IfStatement](t, program.Statements[0])
		if len(decision.Then.Statements) != 1 {
			t.Fatalf("block statement count = %d, want 1", len(decision.Then.Statements))
		}
		show := requireStatement[*ShowStatement](t, program.Statements[1])
		literal := requireExpression[*StringLiteral](t, show.Expression)
		if literal.Value != "Depois do bloco" {
			t.Fatalf("following command was not preserved: %#v", literal)
		}
	})

	t.Run("valid interpolation remains valid", func(t *testing.T) {
		program, lexical, syntactic := parseSourceWithLexicalDiagnostics(t, `escreva "${(1 + 2) * 3}"`)
		if len(lexical) != 0 || len(syntactic) != 0 || !program.Valid {
			t.Fatalf("valid interpolation was rejected: lexical=%#v syntactic=%#v program=%#v", lexical, syntactic, program)
		}
	})
}

func TestIntegratedInvalidUTF8WithTabsAndMultipleInterpolationsBlocksSemantics(t *testing.T) {
	invalid := string([]byte{0xff})
	value := "á😀\t${" + invalid + "} ${1 + " + invalid + "} ${2 + 3} $ausente"
	source := "se verdadeiro:\n\tescreva \"" + value + "\"\nescreva 99"
	result := runSemanticPipelineForTest(source)
	combined := appendDiagnostics(result.lexicalDiagnostics, result.syntacticDiagnostics)

	// Cada tabulação, caractere Unicode e byte inválido ocupa uma coluna de
	// origem. A indentação visual do tab não deve deslocar os diagnósticos.
	assertDiagnosticPositionsContaining(t, combined, "UTF-8", []SourcePosition{
		{Line: 2, Column: 16},
		{Line: 2, Column: 25},
	})
	if len(result.lexicalDiagnostics) != 2 || len(combined) != 2 {
		t.Fatalf("invalid bytes were lost or diagnosed twice: lexical=%#v syntactic=%#v",
			result.lexicalDiagnostics, result.syntacticDiagnostics)
	}
	if result.program == nil || !result.program.Valid || len(result.syntacticDiagnostics) != 0 {
		t.Fatalf("UTF-8 errors must remain lexical: %#v", result)
	}
	if result.semanticRan || len(result.semanticDiagnostics) != 0 {
		t.Fatalf("lexical failure must block Analyze even with Program.Valid == true: %#v", result)
	}

	// O parser mantém a estrutura parcial, inclusive as partes independentes,
	// sem consumir o DEDENT que separa o comando posterior do corpo do se.
	if len(result.program.Statements) != 2 {
		t.Fatalf("statement count = %d, want 2", len(result.program.Statements))
	}
	decision := requireStatement[*IfStatement](t, result.program.Statements[0])
	if decision.Then == nil || len(decision.Then.Statements) != 1 {
		t.Fatalf("block structure was not preserved: %#v", decision.Then)
	}
	show := requireStatement[*ShowStatement](t, decision.Then.Statements[0])
	literal := requireExpression[*StringLiteral](t, show.Expression)
	if literal.Raw != "\""+value+"\"" || literal.Value != value {
		t.Fatalf("original string bytes changed: %#v", literal)
	}
	if len(literal.Parts) != 8 {
		t.Fatalf("string part count = %d, want 8: %#v", len(literal.Parts), literal.Parts)
	}
	for _, index := range []int{1, 3} {
		part := requireStringPart[*StringExpressionPart](t, literal.Parts[index])
		if part.Expression != nil {
			t.Fatalf("UTF-8-compromised expression was not abandoned: %#v", part)
		}
	}
	valid := requireStringPart[*StringExpressionPart](t, literal.Parts[5])
	if expressionShape(valid.Expression) != "(+ 2 3)" || valid.Position != (SourcePosition{Line: 2, Column: 28}) {
		t.Fatalf("independent interpolation or its position was not preserved: %#v", valid)
	}
	reference := requireStringPart[*StringIdentifierPart](t, literal.Parts[7])
	if reference.Name != "ausente" || reference.Position != (SourcePosition{Line: 2, Column: 38}) {
		t.Fatalf("independent reference was not preserved: %#v", reference)
	}
	following := requireStatement[*ShowStatement](t, result.program.Statements[1])
	if expressionShape(following.Expression) != "99" || following.Position.Line != 3 {
		t.Fatalf("command after DEDENT was not preserved: %#v", following)
	}
}

func TestParserPreservesLiteralDollarSignsWithoutInterpolationMarker(t *testing.T) {
	literal := stringLiteralFromSource(t, `escreva "Preço: $ 10; código $5; fim $"`)
	if len(literal.Parts) != 1 {
		t.Fatalf("part count = %d, want literal-only string: %#v", len(literal.Parts), literal.Parts)
	}
	part := requireStringPart[*StringTextPart](t, literal.Parts[0])
	if part.Value != literal.Value {
		t.Fatalf("literal dollar text = %q, want %q", part.Value, literal.Value)
	}
}

func TestSemanticValidatesShortAndExpressionInterpolations(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		`var nome = "Ana"`,
		"var idade = 10",
		"var ativo = verdadeiro",
		`escreva "Olá, $nome. Próxima idade: ${idade + 1}. Ativo: ${ativo e verdadeiro}."`,
	}, "\n"))
}

func TestSemanticAcceptsEveryPrimitiveInterpolationResult(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var quantidade = 10",
		`var nome = "Ana"`,
		"var ativo = verdadeiro",
		`escreva "Número: ${quantidade}; texto: ${nome}; lógico: ${ativo}"`,
	}, "\n"))
}

func TestSemanticReportsInvalidInterpolationReferences(t *testing.T) {
	t.Run("undeclared", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, `escreva "Olá, $nome"`)
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "nome" não foi declarada`)
		if diagnostics[0].Line != 1 || diagnostics[0].Column != 16 {
			t.Fatalf("diagnostic position = %d:%d, want 1:16", diagnostics[0].Line, diagnostics[0].Column)
		}
	})

	t.Run("uninitialized", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, "var nome: texto\n"+`escreva "Olá, $nome"`)
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "nome" ainda não foi inicializada`)
	})

	t.Run("incompatible operation", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			`var nome = "Ana"`,
			`escreva "Resultado: ${nome + 1}"`,
		}, "\n"))
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `operador "+" precisa de operandos do tipo numero`)
	})
}

func TestSemanticInterpolationRespectsScopes(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		`var externa = "fora"`,
		"se verdadeiro:",
		`    var interna = "dentro"`,
		`    escreva "$externa e $interna"`,
		`escreva "$interna"`,
	}, "\n"))
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "interna" não foi declarada`)
}

func TestSemanticInterpolationUsesPathInitialization(t *testing.T) {
	t.Run("initialized in every branch", func(t *testing.T) {
		assertNoSemanticDiagnostics(t, strings.Join([]string{
			"var condicao: logico",
			"leia condicao",
			"var valor: numero",
			"se condicao:",
			"    valor = 1",
			"senao:",
			"    valor = 2",
			`escreva "Valor: $valor"`,
		}, "\n"))
	})

	t.Run("missing branch initialization", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"var condicao: logico",
			"leia condicao",
			"var valor: numero",
			"se condicao:",
			"    valor = 1",
			`escreva "Valor: $valor"`,
		}, "\n"))
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "valor" ainda não foi inicializada`)
	})
}

func TestInterpolationUsesCanonicalUnicodeNamesAndSourceColumns(t *testing.T) {
	composed := "média"
	decomposed := "me\u0301dia"
	assertNoSemanticDiagnostics(t, `var `+composed+` = 10`+"\n"+`escreva "Valor: $`+decomposed+`"`)

	literal := stringLiteralFromSource(t, `escreva "Valor: $`+decomposed+`"`)
	reference := requireStringPart[*StringIdentifierPart](t, literal.Parts[1])
	if reference.Name != decomposed || reference.CanonicalName != composed {
		t.Fatalf("Unicode identity was not preserved: %#v", reference)
	}

	diagnostics := analyzeSourceForTest(t, `escreva "á😀 $ausente"`)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "ausente" não foi declarada`)
	if diagnostics[0].Line != 1 || diagnostics[0].Column != 14 {
		t.Fatalf("diagnostic position = %d:%d, want 1:14", diagnostics[0].Line, diagnostics[0].Column)
	}
}

func TestSemanticValidatesInterpolatedStringsInInitializersAndAssignments(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		`var nome = "Ana"`,
		`var mensagem: texto = "Olá, $nome"`,
		`mensagem = "Nome válido: ${nome}"`,
		"escreva mensagem",
	}, "\n"))

	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		`var mensagem: texto = "Olá, $ausente"`,
		`mensagem = "Ainda ausente: ${outra}"`,
	}, "\n"))
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostic count = %d, want 2: %#v", len(diagnostics), diagnostics)
	}
	requireSemanticDiagnosticContaining(t, diagnostics, `variável "ausente" não foi declarada`)
	requireSemanticDiagnosticContaining(t, diagnostics, `variável "outra" não foi declarada`)
}

func stringLiteralFromSource(t *testing.T, source string) *StringLiteral {
	t.Helper()
	program := mustParseSource(t, source)
	show := requireStatement[*ShowStatement](t, program.Statements[0])
	return requireExpression[*StringLiteral](t, show.Expression)
}

func requireStringPart[T StringPart](t *testing.T, part StringPart) T {
	t.Helper()
	typed, ok := part.(T)
	if !ok {
		var zero T
		t.Fatalf("string part = %T, want %T", part, zero)
	}
	return typed
}

func parseSourceWithLexicalDiagnostics(t *testing.T, source string) (*Program, []Diagnostic, []Diagnostic) {
	t.Helper()
	tokens, lexical := Lex(source)
	program, syntactic := Parse(tokens)
	return program, lexical, syntactic
}

func appendDiagnostics(groups ...[]Diagnostic) []Diagnostic {
	var combined []Diagnostic
	for _, group := range groups {
		combined = append(combined, group...)
	}
	return combined
}

func assertDiagnosticPositionsContaining(t *testing.T, diagnostics []Diagnostic, messagePart string, want []SourcePosition) {
	t.Helper()
	var got []SourcePosition
	for _, diagnostic := range diagnostics {
		if strings.Contains(diagnostic.Message, messagePart) {
			got = append(got, SourcePosition{Line: diagnostic.Line, Column: diagnostic.Column})
		}
	}
	if len(got) != len(want) {
		t.Fatalf("diagnostic positions containing %q = %#v, want %#v; all diagnostics: %#v", messagePart, got, want, diagnostics)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("diagnostic positions containing %q = %#v, want %#v", messagePart, got, want)
		}
	}
}
