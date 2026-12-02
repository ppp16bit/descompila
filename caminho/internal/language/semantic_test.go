package language

import (
	"reflect"
	"strings"
	"testing"
)

func TestAnalyzeRejectsNilProgram(t *testing.T) {
	diagnostics := Analyze(nil)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, "AST do programa não foi fornecida")
	if diagnostics[0].Line != 1 || diagnostics[0].Column != 1 {
		t.Fatalf("fallback position = %d:%d, want 1:1", diagnostics[0].Line, diagnostics[0].Column)
	}
}

func TestAnalyzeRejectsSyntacticallyInvalidProgram(t *testing.T) {
	program := &Program{
		Position: SourcePosition{Line: 7, Column: 9},
		Valid:    false,
	}

	diagnostics := Analyze(program)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, "AST possui erros sintáticos")
	if diagnostics[0].Line != 1 || diagnostics[0].Column != 1 {
		t.Fatalf("refusal position = %d:%d, want fallback 1:1", diagnostics[0].Line, diagnostics[0].Column)
	}
	if program.Valid {
		t.Fatal("Analyze changed an invalid Program.Valid value")
	}
}

func TestAnalyzeDoesNotTraversePartialInvalidAST(t *testing.T) {
	partialDeclaration := &VariableDeclaration{
		Name:          "incompleta",
		CanonicalName: "incompleta",
	}
	program := &Program{
		Statements: []Statement{
			partialDeclaration,
			&ShowStatement{},
		},
		Valid: false,
	}

	diagnostics := Analyze(program)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, "AST possui erros sintáticos")
	if program.Statements[0] != partialDeclaration || len(program.Statements) != 2 {
		t.Fatal("Analyze changed the partial AST while refusing it")
	}
}

func TestAnalyzeAcceptsValidSyntaxWithSemanticError(t *testing.T) {
	program := mustParseSource(t, "var idade: numero\nescreva idade")
	diagnostics := Analyze(program)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "idade" ainda não foi inicializada`)
	if !program.Valid {
		t.Fatal("semantic diagnostics changed Program.Valid")
	}
}

func TestAnalyzeAcceptsValidProgramWithoutDiagnostics(t *testing.T) {
	program := mustParseSource(t, "var idade = 10\nescreva idade")
	if diagnostics := Analyze(program); len(diagnostics) != 0 {
		t.Fatalf("unexpected semantic diagnostics: %#v", diagnostics)
	}
}

func TestSemanticPipelineAnalyzesApprovedProgram(t *testing.T) {
	result := runSemanticPipelineForTest("var idade = 10\nescreva idade")
	if len(result.lexicalDiagnostics) != 0 || len(result.syntacticDiagnostics) != 0 {
		t.Fatalf("unexpected earlier diagnostics: lexical=%#v syntactic=%#v", result.lexicalDiagnostics, result.syntacticDiagnostics)
	}
	if result.program == nil || !result.program.Valid || !result.semanticRan {
		t.Fatalf("approved AST did not reach semantic analysis: %#v", result)
	}
	if len(result.semanticDiagnostics) != 0 {
		t.Fatalf("unexpected semantic diagnostics: %#v", result.semanticDiagnostics)
	}
}

func TestSemanticPipelineStopsAfterLexicalDiagnostics(t *testing.T) {
	result := runSemanticPipelineForTest("escreva ausente @")
	if len(result.lexicalDiagnostics) != 1 {
		t.Fatalf("lexical diagnostic count = %d, want 1: %#v", len(result.lexicalDiagnostics), result.lexicalDiagnostics)
	}
	if !strings.Contains(result.lexicalDiagnostics[0].Message, "não é reconhecido") ||
		result.lexicalDiagnostics[0].Line != 1 ||
		result.lexicalDiagnostics[0].Column != 17 {
		t.Fatalf("lexical diagnostic was not preserved: %#v", result.lexicalDiagnostics[0])
	}
	if result.program == nil || !result.program.Valid || len(result.syntacticDiagnostics) != 0 {
		t.Fatalf("parser should still produce syntactically valid AST: program=%#v diagnostics=%#v", result.program, result.syntacticDiagnostics)
	}
	if result.semanticRan || len(result.semanticDiagnostics) != 0 {
		t.Fatalf("semantic analysis ran after lexical failure: %#v", result.semanticDiagnostics)
	}
}

func TestSemanticPipelineStopsAfterSyntacticDiagnostics(t *testing.T) {
	result := runSemanticPipelineForTest("escreva\nescreva ausente")
	if len(result.lexicalDiagnostics) != 0 {
		t.Fatalf("unexpected lexical diagnostics: %#v", result.lexicalDiagnostics)
	}
	if result.program == nil || result.program.Valid || len(result.syntacticDiagnostics) == 0 {
		t.Fatalf("expected a syntactically invalid partial AST: program=%#v diagnostics=%#v", result.program, result.syntacticDiagnostics)
	}
	if !strings.Contains(result.syntacticDiagnostics[0].Message, "expressão") {
		t.Fatalf("syntax diagnostic was not preserved: %#v", result.syntacticDiagnostics)
	}
	if result.semanticRan || len(result.semanticDiagnostics) != 0 {
		t.Fatalf("semantic analysis ran after syntax failure: %#v", result.semanticDiagnostics)
	}
}

func TestSemanticPipelineStopsAfterMalformedInterpolation(t *testing.T) {
	result := runSemanticPipelineForTest(`escreva "${}"` + "\nescreva ausente")
	if len(result.lexicalDiagnostics) != 0 {
		t.Fatalf("unexpected lexical diagnostics: %#v", result.lexicalDiagnostics)
	}
	if result.program == nil || result.program.Valid || len(result.syntacticDiagnostics) == 0 {
		t.Fatalf("expected interpolation syntax failure: program=%#v diagnostics=%#v", result.program, result.syntacticDiagnostics)
	}
	if !strings.Contains(result.syntacticDiagnostics[0].Message, "Escreva um valor ou cálculo entre ${ e }") {
		t.Fatalf("interpolation diagnostic was not preserved: %#v", result.syntacticDiagnostics)
	}
	if result.semanticRan || len(result.semanticDiagnostics) != 0 {
		t.Fatalf("semantic analysis ran after malformed interpolation: %#v", result.semanticDiagnostics)
	}
}

func TestAnalyzePreservesValidProgramAndAST(t *testing.T) {
	source := "var idade: numero\nescreva idade"
	program := mustParseSource(t, source)
	want := mustParseSource(t, source)

	diagnostics := Analyze(program)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "idade" ainda não foi inicializada`)

	if !program.Valid {
		t.Fatal("Analyze changed Program.Valid")
	}
	if !reflect.DeepEqual(program, want) {
		t.Fatalf("Analyze changed the AST:\n got: %#v\nwant: %#v", program, want)
	}
}

func TestAnalyzeIsRepeatableForValidAST(t *testing.T) {
	program := mustParseSource(t, "var idade: numero\nescreva idade\nescreva ausente")
	first := Analyze(program)
	second := Analyze(program)

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("repeated analysis changed diagnostics:\nfirst: %#v\nsecond: %#v", first, second)
	}
	if len(first) != 2 {
		t.Fatalf("diagnostic count = %d, want 2: %#v", len(first), first)
	}
}

func TestSemanticAcceptsTypedDeclarationWithCompatibleValue(t *testing.T) {
	assertNoSemanticDiagnostics(t, "var idade: numero = 10\nescreva idade")
}

func TestSemanticRejectsTypedDeclarationWithIncompatibleValue(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, `var idade: numero = "dez"`)
	requireSemanticDiagnosticContaining(t, diagnostics, "do tipo numero")
	requireSemanticDiagnosticContaining(t, diagnostics, "do tipo texto")
}

func TestSemanticInfersTypesFromInitializers(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var idade = 10",
		`var nome = "Ana"`,
		"var aprovado = verdadeiro",
		"escreva idade + 1",
		"escreva nome == \"Ana\"",
		"escreva aprovado e verdadeiro",
	}, "\n"))
}

func TestSemanticRejectsDeclarationWithoutTypeOrValue(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, "var idade")
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `precisa declarar um tipo ou receber um valor inicial`)
}

func TestSemanticKeepsInvalidDeclarationInvalidAfterAssignments(t *testing.T) {
	program := mustParseSource(t, strings.Join([]string{
		"var valor",
		"valor = 10",
		`valor = "dez"`,
		"escreva valor",
	}, "\n"))
	analyzer := &semanticAnalyzer{symbols: newSymbolTable()}
	analyzer.analyzeStatements(program.Statements, newInitializationState(), true)

	requireSingleSemanticDiagnosticContaining(t, analyzer.diagnostics, "precisa declarar um tipo")
	symbol, declared := analyzer.symbols.resolve("valor", "valor")
	if !declared {
		t.Fatal("invalid declaration was not retained for recovery")
	}
	if !symbol.Invalid || symbol.Type != unknownType || symbol.Initialized {
		t.Fatalf("invalid symbol was silently recovered: %#v", symbol)
	}
}

func TestSemanticPropagatesInvalidInitializersWithoutCascades(t *testing.T) {
	tests := []struct {
		name       string
		source     string
		message    string
		symbolName string
		wantType   TypeName
	}{
		{
			name: "invalid symbol reference",
			source: strings.Join([]string{
				"var origem",
				"var derivada = origem",
				"escreva derivada",
				"escreva derivada",
			}, "\n"),
			message:    "precisa declarar um tipo",
			symbolName: "derivada",
		},
		{
			name: "undeclared reference",
			source: strings.Join([]string{
				"var derivada = ausente",
				"escreva derivada",
				"escreva derivada",
			}, "\n"),
			message:    `variável "ausente" não foi declarada`,
			symbolName: "derivada",
		},
		{
			name: "incompatible operation",
			source: strings.Join([]string{
				`var derivada = "texto" + 1`,
				"escreva derivada",
				"escreva derivada",
			}, "\n"),
			message:    `operador "+" precisa de operandos do tipo numero`,
			symbolName: "derivada",
		},
		{
			name: "short interpolation",
			source: strings.Join([]string{
				"var origem",
				`var derivada = "$origem"`,
				"escreva derivada",
				"escreva derivada",
			}, "\n"),
			message:    "precisa declarar um tipo",
			symbolName: "derivada",
			wantType:   TypeText,
		},
		{
			name: "expression interpolation",
			source: strings.Join([]string{
				"var origem",
				`var derivada = "${origem}"`,
				"escreva derivada",
				"escreva derivada",
			}, "\n"),
			message:    "precisa declarar um tipo",
			symbolName: "derivada",
			wantType:   TypeText,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program := mustParseSource(t, test.source)
			analyzer := &semanticAnalyzer{symbols: newSymbolTable()}
			analyzer.analyzeStatements(program.Statements, newInitializationState(), true)

			requireSingleSemanticDiagnosticContaining(t, analyzer.diagnostics, test.message)
			symbol, declared := analyzer.symbols.resolve(test.symbolName, test.symbolName)
			if !declared {
				t.Fatalf("dependent symbol %q was not retained", test.symbolName)
			}
			if !symbol.Invalid || symbol.Initialized || symbol.Type != test.wantType {
				t.Fatalf("dependent symbol did not preserve its invalid state: %#v", symbol)
			}
		})
	}
}

func TestSemanticPropagatesInvalidInitializersTransitively(t *testing.T) {
	program := mustParseSource(t, strings.Join([]string{
		"var origem",
		"var intermediaria = origem",
		"var derivada = intermediaria",
		"escreva derivada",
		"escreva derivada",
	}, "\n"))
	analyzer := &semanticAnalyzer{symbols: newSymbolTable()}
	analyzer.analyzeStatements(program.Statements, newInitializationState(), true)

	requireSingleSemanticDiagnosticContaining(t, analyzer.diagnostics, "precisa declarar um tipo")
	for _, name := range []string{"origem", "intermediaria", "derivada"} {
		symbol, declared := analyzer.symbols.resolve(name, name)
		if !declared || !symbol.Invalid || symbol.Initialized {
			t.Fatalf("symbol %q did not retain the propagated error: %#v", name, symbol)
		}
	}
}

func TestSemanticKeepsIndependentErrorsInInvalidInitializers(t *testing.T) {
	t.Run("other binary operand", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"var origem",
			"var derivada = origem + ausente",
			"escreva derivada",
		}, "\n"))
		requireSemanticDiagnosticsExactly(t, diagnostics,
			"precisa declarar um tipo",
			`variável "ausente" não foi declarada`,
		)
	})

	t.Run("other interpolation parts", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"var origem",
			`var derivada = "$origem $ausente ${origem + outra}"`,
			"escreva derivada",
		}, "\n"))
		requireSemanticDiagnosticsExactly(t, diagnostics,
			"precisa declarar um tipo",
			`variável "ausente" não foi declarada`,
			`variável "outra" não foi declarada`,
		)
	})
}

func TestSemanticPreservesDeclaredTypeOnInvalidInitializer(t *testing.T) {
	t.Run("invalid reference does not cause later cascades", func(t *testing.T) {
		program := mustParseSource(t, strings.Join([]string{
			"var valor: numero = ausente",
			"valor = 10",
			"escreva valor",
			"escreva valor",
		}, "\n"))
		analyzer := &semanticAnalyzer{symbols: newSymbolTable()}
		analyzer.analyzeStatements(program.Statements, newInitializationState(), true)

		requireSingleSemanticDiagnosticContaining(t, analyzer.diagnostics, `variável "ausente" não foi declarada`)
		symbol, declared := analyzer.symbols.resolve("valor", "valor")
		if !declared || !symbol.Invalid || symbol.Type != TypeNumber || symbol.Initialized {
			t.Fatalf("declared type or invalid state was lost: %#v", symbol)
		}
	})

	t.Run("type mismatch compromises declaration", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			`var valor: numero = "texto"`,
			"escreva valor",
			"escreva valor",
		}, "\n"))
		requireSingleSemanticDiagnosticContaining(t, diagnostics, "recebeu um valor do tipo texto")
	})

	t.Run("known initializer type still checks independent mismatch", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"var origem",
			`var valor: numero = "$origem"`,
			"escreva valor",
		}, "\n"))
		requireSemanticDiagnosticsExactly(t, diagnostics,
			"precisa declarar um tipo",
			"recebeu um valor do tipo texto",
		)
	})

	t.Run("known type still checks independent assignment", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"var valor: numero = ausente",
			`valor = "texto"`,
		}, "\n"))
		requireSemanticDiagnosticsExactly(t, diagnostics,
			`variável "ausente" não foi declarada`,
			"recebeu um valor do tipo texto",
		)
	})
}

func TestSemanticChecksKnownTypesOfInvalidExpressions(t *testing.T) {
	tests := []struct {
		name, declaredType, use, message string
		line, column                     int
	}{
		{"binary left", "texto", "escreva valor + 1", `operador "+" precisa de operandos do tipo numero`, 2, 15},
		{"binary right", "texto", "escreva 1 + valor", `operador "+" precisa de operandos do tipo numero`, 2, 11},
		{"unary", "texto", "escreva -valor", `operador "-" precisa de um operando do tipo numero`, 2, 9},
		{"logical unary", "texto", "escreva nao valor", `operador "nao" precisa de um operando do tipo logico`, 2, 9},
		{"logical binary", "texto", "escreva valor e verdadeiro", `operador "e" precisa de operandos do tipo logico`, 2, 15},
		{"comparison", "texto", "escreva valor < 1", `operador "<" precisa de operandos do tipo numero`, 2, 15},
		{"equality", "texto", "escreva valor == 1", "valores do mesmo tipo", 2, 15},
		{"condition", "texto", "se valor:\n    escreva 1", "precisa ser do tipo logico", 2, 4},
		{"nested compatible operation in condition", "numero", "se -(valor + 1):\n    escreva 1", "precisa ser do tipo logico", 2, 4},
		{"range bound", "texto", "para i em valor..2:\n    escreva i", "precisa ser do tipo numero", 2, 11},
		{"interpolated binary", "texto", `escreva "${valor + 1}"`, `operador "+" precisa de operandos do tipo numero`, 2, 18},
		{"interpolated unary", "texto", `escreva "${-valor}"`, `operador "-" precisa de um operando do tipo numero`, 2, 12},
		{"invalid string condition", "texto", `se "$valor":` + "\n    escreva 1", "precisa ser do tipo logico", 2, 4},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source := "var valor: " + test.declaredType + " = ausente\n" + test.use
			diagnostics := analyzeSourceForTest(t, source)
			requireSemanticDiagnosticsExactly(t, diagnostics,
				`variável "ausente" não foi declarada`, test.message)
			if diagnostics[0].Line != 1 || diagnostics[0].Column != len("var valor: "+test.declaredType+" = ")+1 {
				t.Fatalf("original diagnostic position changed: %#v", diagnostics)
			}
			if diagnostics[1].Line != test.line || diagnostics[1].Column != test.column {
				t.Fatalf("independent diagnostic position = %d:%d, want %d:%d: %#v",
					diagnostics[1].Line, diagnostics[1].Column, test.line, test.column, diagnostics)
			}
		})
	}
}

func TestSemanticCompatibleKnownTypesDoNotRepairInvalidExpressions(t *testing.T) {
	tests := []struct {
		name, declaredType, expression string
		wantType                       TypeName
	}{
		{"arithmetic and unary", "numero", "-(valor + 1)", TypeNumber},
		{"logical operators", "logico", "nao valor e verdadeiro ou falso", TypeLogical},
		{"ordered comparison", "numero", "valor >= 1", TypeLogical},
		{"equality", "texto", `valor == "texto"`, TypeLogical},
		{"inequality", "numero", "1 != valor", TypeLogical},
		{"interpolation", "numero", `"${-(valor + 1)}"`, TypeText},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program := mustParseSource(t, strings.Join([]string{
				"var valor: " + test.declaredType + " = ausente",
				"var intermediaria = " + test.expression,
				"var derivada = intermediaria",
				"escreva derivada",
				"escreva derivada",
				"leia intermediaria",
				"intermediaria = " + test.expression,
			}, "\n"))
			analyzer := &semanticAnalyzer{symbols: newSymbolTable()}
			flow := analyzer.analyzeStatements(program.Statements, newInitializationState(), true)
			requireSingleSemanticDiagnosticContaining(t, analyzer.diagnostics, `variável "ausente" não foi declarada`)
			for _, name := range []string{"valor", "intermediaria", "derivada"} {
				symbol, declared := analyzer.symbols.resolve(name, name)
				if !declared || !symbol.Invalid || symbol.Initialized || flow.state.isInitialized(symbol) {
					t.Fatalf("invalid declaration was repaired: %s = %#v", name, symbol)
				}
				if name != "valor" && symbol.Type != test.wantType {
					t.Fatalf("known type for %s = %q, want %q", name, symbol.Type, test.wantType)
				}
			}
		})
	}
}

func TestSemanticKnownInvalidResultDoesNotInitializeAssignmentTarget(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var origem: numero = ausente",
		"var destino: numero",
		"destino = origem + 1",
		"escreva destino",
	}, "\n"))
	requireSemanticDiagnosticsExactly(t, diagnostics,
		`variável "ausente" não foi declarada`,
		`variável "destino" ainda não foi inicializada`,
	)
	if diagnostics[0].Line != 1 || diagnostics[1].Line != 4 || diagnostics[1].Column != 9 {
		t.Fatalf("unexpected diagnostic origins: %#v", diagnostics)
	}
}

func TestSemanticUninitializedExpressionPreservesKnownType(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var valor: texto",
		"escreva valor + 1",
		"leia valor",
		"escreva valor",
	}, "\n"))
	requireSemanticDiagnosticsExactly(t, diagnostics,
		`variável "valor" ainda não foi inicializada`,
		`operador "+" precisa de operandos do tipo numero`,
	)
	if diagnostics[0].Line != 2 || diagnostics[0].Column != 9 ||
		diagnostics[1].Line != 2 || diagnostics[1].Column != 15 {
		t.Fatalf("unexpected diagnostic origins: %#v", diagnostics)
	}
}

func TestSemanticUnknownTypesDoNotCauseSpeculativeMismatches(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var valor",
		"escreva valor + 1",
		"escreva -valor",
		"escreva valor == 1",
		"se valor:",
		"    escreva 1",
		`escreva "${valor + 1} ${-valor}"`,
	}, "\n"))
	requireSingleSemanticDiagnosticContaining(t, diagnostics, "precisa declarar um tipo")
	if diagnostics[0].Line != 1 || diagnostics[0].Column != 1 {
		t.Fatalf("unexpected diagnostic origin: %#v", diagnostics)
	}
}

func TestSemanticKnownInvalidTypesPreserveIndependentReferences(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var valor: texto = ausente",
		`var derivada = "${valor + 1} ${-valor} $outra ${valor + terceira}"`,
		"escreva derivada",
		"escreva derivada",
	}, "\n"))
	requireSemanticDiagnosticsExactly(t, diagnostics,
		`variável "ausente" não foi declarada`,
		`operador "+" precisa de operandos do tipo numero`,
		`operador "-" precisa de um operando do tipo numero`,
		`variável "outra" não foi declarada`,
		`variável "terceira" não foi declarada`,
	)
	for i, diagnostic := range diagnostics {
		wantLine := 2
		if i == 0 {
			wantLine = 1
		}
		if diagnostic.Line != wantLine || diagnostic.Column < 1 {
			t.Fatalf("unexpected diagnostic origin: %#v", diagnostic)
		}
	}
}

func TestSemanticInvalidAssignmentStillDoesNotCompromiseValidDeclaration(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var condicao: logico",
		"leia condicao",
		"var valor: numero",
		"se condicao:",
		"    valor = ausente",
		"senao:",
		"    valor = 10",
		"escreva valor",
	}, "\n"))
	requireSemanticDiagnosticsExactly(t, diagnostics,
		`variável "ausente" não foi declarada`,
		`variável "valor" ainda não foi inicializada`,
	)
}

func TestSemanticAcceptsCompatibleAssignmentAndInitializesVariable(t *testing.T) {
	assertNoSemanticDiagnostics(t, "var idade: numero\nidade = 10\nescreva idade")
}

func TestSemanticRejectsIncompatibleAssignment(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, "var idade = 10\nidade = \"Ana\"")
	requireSingleSemanticDiagnosticContaining(t, diagnostics, "recebeu um valor do tipo texto")
}

func TestSemanticRejectsUndeclaredVariableUse(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, "escreva idade")
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "idade" não foi declarada`)
}

func TestSemanticRejectsUninitializedVariableUse(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, "var idade: numero\nescreva idade")
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "idade" ainda não foi inicializada`)
}

func TestSemanticRejectsRedeclarationInSameScope(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, "var idade = 10\nvar idade: numero")
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `já foi declarada em um escopo visível`)
}

func TestSemanticUsesNestedScopes(t *testing.T) {
	source := strings.Join([]string{
		"var externa = 1",
		"se verdadeiro:",
		"    escreva externa",
		"    var interna = 2",
		"escreva interna",
	}, "\n")
	diagnostics := analyzeSourceForTest(t, source)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "interna" não foi declarada`)
}

func TestSemanticRepeatInitializationIsVisibleAfterNormalExit(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var externa: numero",
		"repita:",
		"    externa = 1",
		"    escreva externa",
		"enquanto externa < 2",
		"escreva externa",
	}, "\n"))
}

func TestSemanticRejectsShadowingInInnerScope(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var valor = 1",
		"se verdadeiro:",
		`    var valor = "interno"`,
	}, "\n"))
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `já foi declarada em um escopo visível`)
}

func TestSemanticAllowsSameNameInIndependentSiblingBlocks(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"se verdadeiro:",
		"    var local = 1",
		"senao:",
		"    var local = 2",
	}, "\n"))
}

func TestSemanticReadInitializesTypedVariable(t *testing.T) {
	assertNoSemanticDiagnostics(t, "var idade: numero\nleia idade\nescreva idade")
}

func TestSemanticRejectsReadWithoutKnownType(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, "var idade\nleia idade")
	requireSemanticDiagnosticContaining(t, diagnostics, "não possui um tipo definido")
}

func TestSemanticRejectsAssignmentAndReadOfUndeclaredVariables(t *testing.T) {
	for _, source := range []string{"idade = 10", "leia idade"} {
		t.Run(source, func(t *testing.T) {
			diagnostics := analyzeSourceForTest(t, source)
			requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "idade" não foi declarada`)
		})
	}
}

func TestSemanticChecksArithmeticOperators(t *testing.T) {
	assertNoSemanticDiagnostics(t, "escreva +10 + 2 * 3 - 4 / 2")

	diagnostics := analyzeSourceForTest(t, `escreva "texto" + 1`)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `operador "+" precisa de operandos do tipo numero`)
}

func TestSemanticChecksLogicalOperators(t *testing.T) {
	assertNoSemanticDiagnostics(t, "escreva verdadeiro e nao falso ou verdadeiro")

	diagnostics := analyzeSourceForTest(t, "escreva 1 e verdadeiro")
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `operador "e" precisa de operandos do tipo logico`)
}

func TestSemanticChecksComparisonOperators(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"escreva 1 < 2",
		"escreva 1 >= 2",
		`escreva "a" == "b"`,
		"escreva verdadeiro != falso",
	}, "\n"))

	t.Run("ordered comparison requires numbers", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, `escreva "a" < "b"`)
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `operandos do tipo numero`)
	})
	t.Run("equality requires equal types", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, `escreva 1 == "1"`)
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `valores do mesmo tipo`)
	})
}

func TestSemanticRejectsNonLogicalConditions(t *testing.T) {
	source := strings.Join([]string{
		"se 1:",
		"    escreva 1",
		"enquanto \"texto\":",
		"    pare",
		"repita:",
		"    escreva 1",
		"enquanto 2",
	}, "\n")
	diagnostics := analyzeSourceForTest(t, source)
	if len(diagnostics) != 3 {
		t.Fatalf("diagnostic count = %d, want 3: %#v", len(diagnostics), diagnostics)
	}
	for _, command := range []string{`condição de "se"`, `condição de "enquanto"`, `enquanto final de 'repita'`} {
		requireSemanticDiagnosticContaining(t, diagnostics, command)
	}
}

func TestSemanticRejectsInvalidForBounds(t *testing.T) {
	source := strings.Join([]string{
		`para i em "inicio"..verdadeiro:`,
		"    escreva i",
	}, "\n")
	diagnostics := analyzeSourceForTest(t, source)
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostic count = %d, want 2: %#v", len(diagnostics), diagnostics)
	}
	requireSemanticDiagnosticContaining(t, diagnostics, "início do intervalo")
	requireSemanticDiagnosticContaining(t, diagnostics, "fim do intervalo")
}

func TestSemanticHandlesForIteratorScopeAndType(t *testing.T) {
	t.Run("new iterator is local and initialized", func(t *testing.T) {
		source := strings.Join([]string{
			"para i em 1..2:",
			"    escreva i",
			"escreva i",
		}, "\n")
		diagnostics := analyzeSourceForTest(t, source)
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "i" não foi declarada`)
	})

	t.Run("collision preserves uninitialized external symbol", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"var i: numero",
			"para i em 1..2:",
			"    escreva i",
			"escreva i",
		}, "\n"))
		if len(diagnostics) != 2 {
			t.Fatalf("diagnostic count = %d, want 2: %#v", len(diagnostics), diagnostics)
		}
		requireSemanticDiagnosticContaining(t, diagnostics, "já foi declarada em um escopo visível")
		requireSemanticDiagnosticContaining(t, diagnostics, `variável "i" ainda não foi inicializada`)
	})

	t.Run("collision does not change initialized external symbol", func(t *testing.T) {
		source := strings.Join([]string{
			`var i = "texto"`,
			"para i em 1..2:",
			"    escreva i + 1",
			`escreva i == "texto"`,
		}, "\n")
		diagnostics := analyzeSourceForTest(t, source)
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `já foi declarada em um escopo visível`)
	})
}

func TestSemanticAllowsForIteratorReferences(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var limite = 10",
		"para i em 1..limite:",
		"    escreva i",
		"    var dobro = i * 2",
		`    escreva "Contador: $i; dobro: $dobro; próximo: ${i + 1}"`,
	}, "\n"))
}

func TestSemanticRejectsDirectWritesToForIterator(t *testing.T) {
	t.Run("assignment", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"para i em 1..10:",
			"    i = 7",
			"    escreva i + 1",
		}, "\n"))
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `contador "i" é controlado pelo laço para e não pode receber uma atribuição`)
		if diagnostics[0].Line != 2 || diagnostics[0].Column != 5 {
			t.Fatalf("assignment target position = %d:%d, want 2:5", diagnostics[0].Line, diagnostics[0].Column)
		}
	})

	t.Run("read", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"para i em 1..10:",
			"    leia   i",
			"    escreva i",
		}, "\n"))
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `contador "i" é controlado pelo laço para e não pode receber entrada com leia`)
		if diagnostics[0].Line != 2 || diagnostics[0].Column != 12 {
			t.Fatalf("read target position = %d:%d, want 2:12", diagnostics[0].Line, diagnostics[0].Column)
		}
	})
}

func TestSemanticRejectsForIteratorWritesInInnerBlocks(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"para i em 1..10:",
		"    se i > 5:",
		"        i = 1",
		"    senao:",
		"        leia i",
	}, "\n"))
	requireSemanticDiagnosticsExactly(t, diagnostics,
		"não pode receber uma atribuição",
		"não pode receber entrada com leia",
	)
	if diagnostics[0].Line != 3 || diagnostics[0].Column != 9 ||
		diagnostics[1].Line != 5 || diagnostics[1].Column != 14 {
		t.Fatalf("unexpected protected target positions: %#v", diagnostics)
	}
}

func TestSemanticProtectsResolvedIteratorsAcrossNestedLoops(t *testing.T) {
	t.Run("distinct iterators remain readable", func(t *testing.T) {
		assertNoSemanticDiagnostics(t, strings.Join([]string{
			"para externo em 1..2:",
			"    para interno em 1..2:",
			"        escreva externo + interno",
			`        escreva "$externo $interno"`,
		}, "\n"))
	})

	t.Run("inner loop cannot write either iterator", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"para externo em 1..2:",
			"    para interno em 1..2:",
			"        externo = 1",
			"        leia interno",
			"        escreva externo + interno",
		}, "\n"))
		requireSemanticDiagnosticsExactly(t, diagnostics,
			`contador "externo" é controlado pelo laço para`,
			`contador "interno" é controlado pelo laço para`,
		)
		if diagnostics[0].Line != 3 || diagnostics[0].Column != 9 ||
			diagnostics[1].Line != 4 || diagnostics[1].Column != 14 {
			t.Fatalf("unexpected nested iterator positions: %#v", diagnostics)
		}
	})
}

func TestSemanticKeepsCommonVariablesWritableAroundFor(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var limite = 3",
		"var comum: numero",
		"para i em 1..limite:",
		"    comum = i",
		"    limite = limite + 1",
		"    escreva comum",
		"escreva limite",
	}, "\n"))
}

func TestSemanticProtectsForIteratorByCanonicalUnicodeIdentity(t *testing.T) {
	composed := "índice"
	decomposed := "i\u0301ndice"
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"para " + composed + " em 1..2:",
		"    " + decomposed + " = 1",
		"    leia " + decomposed,
		"    escreva " + composed,
	}, "\n"))
	requireSemanticDiagnosticsExactly(t, diagnostics,
		"não pode receber uma atribuição",
		"não pode receber entrada com leia",
	)
	for _, diagnostic := range diagnostics {
		if !strings.Contains(diagnostic.Message, decomposed) {
			t.Fatalf("diagnostic did not preserve target spelling %q: %#v", decomposed, diagnostic)
		}
	}
}

func TestSemanticForbiddenForIteratorWritesPreserveStateAndType(t *testing.T) {
	symbol := &Symbol{
		Name:          "i",
		CanonicalName: "i",
		Type:          TypeNumber,
		Initialized:   true,
		ForIterator:   true,
	}
	analyzer := &semanticAnalyzer{symbols: newSymbolTable()}
	if !analyzer.symbols.declare(symbol) {
		t.Fatal("could not install iterator symbol for test")
	}
	state := newInitializationState().with(symbol, true)
	state = analyzer.analyzeAssignment(&Assignment{
		Name:          "i",
		CanonicalName: "i",
		Value:         &NumberLiteral{Raw: "7", Position: SourcePosition{Line: 2, Column: 9}},
		Position:      SourcePosition{Line: 2, Column: 5},
	}, state, true)
	state = analyzer.analyzeRead(&ReadStatement{
		Name:          "i",
		CanonicalName: "i",
		NamePosition:  SourcePosition{Line: 3, Column: 10},
		Position:      SourcePosition{Line: 3, Column: 5},
	}, state, true)

	requireSemanticDiagnosticsExactly(t, analyzer.diagnostics,
		"não pode receber uma atribuição",
		"não pode receber entrada com leia",
	)
	if symbol.Type != TypeNumber || !symbol.Initialized || !symbol.ForIterator || symbol.Invalid {
		t.Fatalf("protected iterator metadata changed: %#v", symbol)
	}
	if !state.isInitialized(symbol) {
		t.Fatal("forbidden write changed the iterator initialization state")
	}
}

func TestSemanticForbiddenForIteratorAssignmentKeepsIndependentChecks(t *testing.T) {
	t.Run("undeclared right operand", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"para i em 1..3:",
			"    i = ausente",
		}, "\n"))
		requireSemanticDiagnosticsExactly(t, diagnostics,
			"não pode receber uma atribuição",
			`variável "ausente" não foi declarada`,
		)
		if diagnostics[0].Line != 2 || diagnostics[0].Column != 5 ||
			diagnostics[1].Line != 2 || diagnostics[1].Column != 9 {
			t.Fatalf("unexpected independent diagnostic positions: %#v", diagnostics)
		}
	})

	t.Run("known incompatible type", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"para i em 1..3:",
			`    i = "texto"`,
		}, "\n"))
		requireSemanticDiagnosticsExactly(t, diagnostics,
			"não pode receber uma atribuição",
			"recebeu um valor do tipo texto",
		)
	})
}

func TestSemanticChecksForIteratorWritesInUnreachableCode(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"para i em 1..3:",
		"    pare",
		"    i = 2",
		"    leia i",
	}, "\n"))
	requireSemanticDiagnosticsExactly(t, diagnostics,
		"não pode receber uma atribuição",
		"não pode receber entrada com leia",
	)
	if diagnostics[0].Line != 3 || diagnostics[1].Line != 4 {
		t.Fatalf("unreachable writes were not diagnosed at their commands: %#v", diagnostics)
	}
}

func TestSemanticForIteratorCollisionRecoveryPreservesExternalSymbol(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var i: numero",
		"para i em 1..2:",
		"    i = 7",
		"    leia i",
		"escreva i",
	}, "\n"))
	requireSemanticDiagnosticsExactly(t, diagnostics,
		"já foi declarada em um escopo visível",
		"não pode receber uma atribuição",
		"não pode receber entrada com leia",
		`variável "i" ainda não foi inicializada`,
	)
	for index, line := range []int{2, 3, 4, 5} {
		if diagnostics[index].Line != line {
			t.Fatalf("diagnostic %d line = %d, want %d: %#v", index, diagnostics[index].Line, line, diagnostics)
		}
	}
}

func TestSemanticDoesNotLeakInitializationFromDecision(t *testing.T) {
	source := strings.Join([]string{
		"var valor: numero",
		"se falso:",
		"    valor = 1",
		"    escreva valor",
		"escreva valor",
	}, "\n")
	diagnostics := analyzeSourceForTest(t, source)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "valor" ainda não foi inicializada`)
}

func TestSemanticDecisionBranchesStartWithIndependentInitialization(t *testing.T) {
	source := strings.Join([]string{
		"var valor: numero",
		"se verdadeiro:",
		"    valor = 1",
		"senao:",
		"    escreva valor",
	}, "\n")
	diagnostics := analyzeSourceForTest(t, source)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "valor" ainda não foi inicializada`)
}

func TestSemanticCombinesInitializationFromEveryDecisionBranch(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var condicao: logico",
		"leia condicao",
		"var valor: numero",
		"se condicao:",
		"    valor = 10",
		"senao:",
		"    valor = 20",
		"escreva valor",
	}, "\n"))
}

func TestSemanticRequiresInitializationInEveryDecisionBranch(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var condicao: logico",
		"leia condicao",
		"var valor: numero",
		"se condicao:",
		"    valor = 10",
		"senao:",
		"    escreva 20",
		"escreva valor",
	}, "\n"))
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "valor" ainda não foi inicializada`)
}

func TestSemanticCombinesMultipleElseIfBranches(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var primeira: logico",
		"var segunda: logico",
		"leia primeira",
		"leia segunda",
		"var valor: numero",
		"se primeira:",
		"    valor = 1",
		"senao se segunda:",
		"    valor = 2",
		"senao se primeira e segunda:",
		"    valor = 3",
		"senao:",
		"    valor = 4",
		"escreva valor",
	}, "\n"))
}

func TestSemanticCombinesNestedDecisions(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var externa: logico",
		"var interna: logico",
		"leia externa",
		"leia interna",
		"var valor: numero",
		"se externa:",
		"    se interna:",
		"        valor = 1",
		"    senao:",
		"        valor = 2",
		"senao:",
		"    valor = 3",
		"escreva valor",
	}, "\n"))
}

func TestSemanticInvalidAssignmentDoesNotInitializeVariable(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var valor: numero",
		`valor = "texto"`,
		"escreva valor",
	}, "\n"))
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostic count = %d, want 2: %#v", len(diagnostics), diagnostics)
	}
	requireSemanticDiagnosticContaining(t, diagnostics, "recebeu um valor do tipo texto")
	requireSemanticDiagnosticContaining(t, diagnostics, `variável "valor" ainda não foi inicializada`)
}

func TestSemanticReadInitializesOnlyItsDecisionPath(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var condicao: logico",
		"leia condicao",
		"var valor: numero",
		"se condicao:",
		"    leia valor",
		"senao:",
		"    escreva valor",
	}, "\n"))
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "valor" ainda não foi inicializada`)
}

func TestSemanticBreakBranchDoesNotReachFollowingCommandInLoopBody(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var condicao: logico",
		"leia condicao",
		"enquanto condicao:",
		"    var valor: numero",
		"    se condicao:",
		"        pare",
		"    senao:",
		"        valor = 10",
		"    escreva valor",
	}, "\n"))
}

func TestSemanticDoesNotLeakAssignmentOrReadFromWhile(t *testing.T) {
	tests := []struct {
		name      string
		operation string
	}{
		{name: "assignment", operation: "valor = 1"},
		{name: "read", operation: "leia valor"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source := strings.Join([]string{
				"var valor: numero",
				"enquanto falso:",
				"    " + test.operation,
				"    escreva valor",
				"escreva valor",
			}, "\n")
			diagnostics := analyzeSourceForTest(t, source)
			requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "valor" ainda não foi inicializada`)
		})
	}
}

func TestSemanticForBodyInitializationIsConservative(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var valor: numero",
		"para i em 1..1:",
		"    valor = i",
		"    escreva valor",
		"escreva valor",
	}, "\n"))
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "valor" ainda não foi inicializada`)
}

func TestSemanticPreservesPreviouslyInitializedVariablesAcrossControlFlow(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var valor = 0",
		"se falso:",
		"    valor = 1",
		"enquanto falso:",
		"    leia valor",
		"repita:",
		"    valor = 2",
		"enquanto falso",
		"escreva valor",
	}, "\n"))
}

func TestSemanticBreakBeforeAssignmentDoesNotInitializeAfterRepeat(t *testing.T) {
	source := strings.Join([]string{
		"var valor: numero",
		"repita:",
		"    pare",
		"    valor = 1",
		"enquanto verdadeiro",
		"escreva valor",
	}, "\n")
	diagnostics := analyzeSourceForTest(t, source)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "valor" ainda não foi inicializada`)
}

func TestSemanticRepeatCombinesInitializationFromEveryNormalPath(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var condicao: logico",
		"leia condicao",
		"var valor: numero",
		"repita:",
		"    se condicao:",
		"        valor = 1",
		"    senao:",
		"        valor = 2",
		"enquanto condicao",
		"escreva valor",
	}, "\n"))
}

func TestSemanticRepeatPreservesInitializationAtBreak(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var valor: numero",
		"repita:",
		"    valor = 10",
		"    pare",
		"enquanto falso",
		"escreva valor",
	}, "\n"))
}

func TestSemanticRepeatCombinesNormalAndBreakExits(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var condicao: logico",
		"leia condicao",
		"var valor: numero",
		"repita:",
		"    valor = 10",
		"    se condicao:",
		"        pare",
		"    senao:",
		"        escreva valor",
		"enquanto condicao",
		"escreva valor",
	}, "\n"))
}

func TestSemanticChecksTypesInUnreachableRepeatCondition(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"repita:",
		"    pare",
		"enquanto 1",
	}, "\n"))
	requireSingleSemanticDiagnosticContaining(t, diagnostics, "precisa ser do tipo logico")
}

func TestSemanticChecksUnreachableRepeatConditionWithoutInitializationCascades(t *testing.T) {
	t.Run("undeclared name", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"repita:",
			"    pare",
			"enquanto ausente",
		}, "\n"))
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "ausente" não foi declarada`)
	})

	t.Run("incompatible operator", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"repita:",
			"    pare",
			`enquanto "texto" + 1`,
		}, "\n"))
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `operador "+" precisa de operandos do tipo numero`)
	})

	t.Run("undeclared interpolation reference", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"repita:",
			"    pare",
			`enquanto "$ausente"`,
		}, "\n"))
		// A referência é inválida, mas a string continua tendo tipo texto:
		// usá-la como condição é uma incompatibilidade independente.
		requireSemanticDiagnosticsExactly(t, diagnostics,
			`variável "ausente" não foi declarada`,
			"precisa ser do tipo logico, mas recebeu texto",
		)
		if diagnostics[0].Line != 3 || diagnostics[0].Column != 12 ||
			diagnostics[1].Line != 3 || diagnostics[1].Column != 10 {
			t.Fatalf("unexpected diagnostic origins: %#v", diagnostics)
		}
	})

	t.Run("uninitialized logical variable only in unreachable condition", func(t *testing.T) {
		assertNoSemanticDiagnostics(t, strings.Join([]string{
			"var condicao: logico",
			"repita:",
			"    pare",
			"enquanto condicao",
		}, "\n"))
	})

	t.Run("reachable use after loop still checks initialization", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"var condicao: logico",
			"repita:",
			"    pare",
			"enquanto condicao",
			"escreva condicao",
		}, "\n"))
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "condicao" ainda não foi inicializada`)
	})
}

func TestSemanticRepeatConditionUsesOnlyNormallyContinuingPaths(t *testing.T) {
	t.Run("normal path initializes condition", func(t *testing.T) {
		assertNoSemanticDiagnostics(t, strings.Join([]string{
			"var opcao: logico",
			"leia opcao",
			"var condicao: logico",
			"repita:",
			"    se opcao:",
			"        pare",
			"    senao:",
			"        leia condicao",
			"enquanto condicao",
		}, "\n"))
	})

	t.Run("break state does not initialize condition", func(t *testing.T) {
		diagnostics := analyzeSourceForTest(t, strings.Join([]string{
			"var opcao: logico",
			"leia opcao",
			"var condicao: logico",
			"repita:",
			"    se opcao:",
			"        leia condicao",
			"        pare",
			"    senao:",
			"        escreva 1",
			"enquanto condicao",
		}, "\n"))
		requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "condicao" ainda não foi inicializada`)
	})
}

func TestSemanticUnreachableCommandsSkipOnlyInitializationChecks(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var valor: numero",
		"repita:",
		"    pare",
		"    escreva valor",
		"    escreva ausente",
		`    escreva "texto" + 1`,
		"    var sem_tipo",
		"enquanto falso",
	}, "\n"))
	requireSemanticDiagnosticsExactly(t, diagnostics,
		`variável "ausente" não foi declarada`,
		`operador "+" precisa de operandos do tipo numero`,
		"precisa declarar um tipo",
	)
}

func TestSemanticUnreachableEffectsDoNotChangeReachableFlow(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var valor: numero",
		"repita:",
		"    pare",
		"    valor = 1",
		"    escreva valor",
		"    pare",
		"enquanto falso",
		"escreva valor",
	}, "\n"))
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "valor" ainda não foi inicializada`)
}

func TestSemanticUnreachableCommandsAreCheckedWithoutChangingReachableFlow(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var valor: numero",
		"repita:",
		"    pare",
		`    valor = "texto"`,
		"enquanto falso",
		"escreva valor",
	}, "\n"))
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostic count = %d, want 2: %#v", len(diagnostics), diagnostics)
	}
	requireSemanticDiagnosticContaining(t, diagnostics, "recebeu um valor do tipo texto")
	requireSemanticDiagnosticContaining(t, diagnostics, `variável "valor" ainda não foi inicializada`)
}

func TestSemanticNestedLoopConsumesOnlyItsOwnBreaks(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var condicao: logico",
		"leia condicao",
		"var valor: numero",
		"repita:",
		"    repita:",
		"        pare",
		"        valor = 1",
		"    enquanto condicao",
		"    valor = 10",
		"enquanto falso",
		"escreva valor",
	}, "\n"))
}

func TestSemanticUnreachableNestedLoopPreservesScope(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, strings.Join([]string{
		"var valor: numero",
		"repita:",
		"    repita:",
		"        pare",
		"        var local = 1",
		"        pare",
		"    enquanto falso",
		"    valor = 10",
		"enquanto falso",
		"escreva valor",
		"escreva local",
	}, "\n"))
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `variável "local" não foi declarada`)
}

func TestSemanticFlowUsesCanonicalUnicodeIdentity(t *testing.T) {
	composed := "média"
	decomposed := "me\u0301dia"
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"var condicao: logico",
		"leia condicao",
		"var " + composed + ": numero",
		"se condicao:",
		"    " + decomposed + " = 1",
		"senao:",
		"    " + composed + " = 2",
		"escreva " + decomposed,
	}, "\n"))
}

func TestSemanticAcceptsBreakInsideLoops(t *testing.T) {
	assertNoSemanticDiagnostics(t, strings.Join([]string{
		"para i em 1..2:",
		"    se verdadeiro:",
		"        pare",
		"enquanto verdadeiro:",
		"    pare",
		"repita:",
		"    pare",
		"enquanto falso",
	}, "\n"))
}

func TestSemanticRejectsBreakOutsideLoop(t *testing.T) {
	diagnostics := analyzeSourceForTest(t, "pare")
	requireSingleSemanticDiagnosticContaining(t, diagnostics, `só pode ser usado dentro de um laço`)
}

func TestSemanticUsesCanonicalUnicodeNames(t *testing.T) {
	composed := "média"
	decomposed := "me\u0301dia"
	assertNoSemanticDiagnostics(t, "var "+composed+" = 10\n"+decomposed+" = 20\nescreva "+decomposed)

	diagnostics := analyzeSourceForTest(t, "var "+composed+" = 10\nvar "+decomposed+" = 20")
	requireSingleSemanticDiagnosticContaining(t, diagnostics, "já foi declarada em um escopo visível")

	nested := strings.Join([]string{
		"var " + composed + " = 10",
		"se verdadeiro:",
		"    var " + decomposed + " = 20",
	}, "\n")
	diagnostics = analyzeSourceForTest(t, nested)
	requireSingleSemanticDiagnosticContaining(t, diagnostics, "já foi declarada em um escopo visível")
}

func analyzeSourceForTest(t *testing.T, source string) []Diagnostic {
	t.Helper()
	program := mustParseSource(t, source)
	return Analyze(program)
}

type semanticPipelineTestResult struct {
	program              *Program
	lexicalDiagnostics   []Diagnostic
	syntacticDiagnostics []Diagnostic
	semanticDiagnostics  []Diagnostic
	semanticRan          bool
}

// runSemanticPipelineForTest demonstrates the coordinator contract without
// introducing a production CLI or executor: parsing may still aid recovery
// after a lexical failure, but semantic analysis only receives an approved AST.
func runSemanticPipelineForTest(source string) semanticPipelineTestResult {
	tokens, lexicalDiagnostics := Lex(source)
	program, syntacticDiagnostics := Parse(tokens)
	result := semanticPipelineTestResult{
		program:              program,
		lexicalDiagnostics:   lexicalDiagnostics,
		syntacticDiagnostics: syntacticDiagnostics,
	}
	if len(lexicalDiagnostics) != 0 ||
		len(syntacticDiagnostics) != 0 ||
		program == nil ||
		!program.Valid {
		return result
	}

	result.semanticRan = true
	result.semanticDiagnostics = Analyze(program)
	return result
}

func assertNoSemanticDiagnostics(t *testing.T, source string) {
	t.Helper()
	diagnostics := analyzeSourceForTest(t, source)
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected semantic diagnostics: %#v", diagnostics)
	}
}

func requireSingleSemanticDiagnosticContaining(t *testing.T, diagnostics []Diagnostic, part string) {
	t.Helper()
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostic count = %d, want 1: %#v", len(diagnostics), diagnostics)
	}
	requireSemanticDiagnosticContaining(t, diagnostics, part)
}

func requireSemanticDiagnosticContaining(t *testing.T, diagnostics []Diagnostic, part string) {
	t.Helper()
	for _, diagnostic := range diagnostics {
		if strings.Contains(diagnostic.Message, part) {
			if diagnostic.Line < 1 || diagnostic.Column < 1 {
				t.Fatalf("diagnostic has invalid position: %#v", diagnostic)
			}
			return
		}
	}
	t.Fatalf("diagnostics %#v do not contain %q", diagnostics, part)
}

func requireSemanticDiagnosticsExactly(t *testing.T, diagnostics []Diagnostic, parts ...string) {
	t.Helper()
	if len(diagnostics) != len(parts) {
		t.Fatalf("diagnostic count = %d, want %d: %#v", len(diagnostics), len(parts), diagnostics)
	}
	for _, part := range parts {
		matches := 0
		for _, diagnostic := range diagnostics {
			if strings.Contains(diagnostic.Message, part) {
				matches++
			}
		}
		if matches != 1 {
			t.Fatalf("diagnostic matches for %q = %d, want 1: %#v", part, matches, diagnostics)
		}
	}
}
