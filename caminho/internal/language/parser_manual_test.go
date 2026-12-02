package language

import (
	"fmt"
	"strings"
	"testing"
)

func TestParserManual(t *testing.T) {
	t.Run("validos", func(t *testing.T) {
		// Programa vazio: Lista pode desaparecer diante de EOF, então a AST não tem comandos.
		t.Run("programa_vazio", func(t *testing.T) {
			program := manualValid(t, "", "Programa válido sem comandos.")
			if len(program.Statements) != 0 {
				t.Fatalf("programa vazio contém %d comandos", len(program.Statements))
			}
		})

		// As quatro declarações aceitam combinações independentes de tipo e inicializador.
		t.Run("declaracoes/quatro_formas", func(t *testing.T) {
			source := "var idade\nvar idade2 = 10\nvar idade3: numero\nvar idade4: numero = 10"
			program := manualValid(t, source, "Cada linha produz uma VariableDeclaration; Type e Initializer ficam nil quando omitidos.")
			if len(program.Statements) != 4 {
				t.Fatalf("declarações = %d, esperado 4", len(program.Statements))
			}
			first := manualNode[*VariableDeclaration](t, program.Statements[0])
			second := manualNode[*VariableDeclaration](t, program.Statements[1])
			third := manualNode[*VariableDeclaration](t, program.Statements[2])
			fourth := manualNode[*VariableDeclaration](t, program.Statements[3])
			if first.Name != "idade" || first.Type != nil || first.Initializer != nil {
				t.Fatalf("primeira declaração inesperada: %#v", first)
			}
			if second.Type != nil || manualExpr[*NumberLiteral](t, second.Initializer).Raw != "10" {
				t.Fatalf("segunda declaração inesperada: %#v", second)
			}
			if third.Type == nil || third.Type.Name != TypeNumber || third.Initializer != nil {
				t.Fatalf("terceira declaração inesperada: %#v", third)
			}
			if fourth.Type == nil || fourth.Type.Name != TypeNumber || manualExpr[*NumberLiteral](t, fourth.Initializer).Raw != "10" {
				t.Fatalf("quarta declaração inesperada: %#v", fourth)
			}
		})

		// A atribuição mantém o nome original e constrói o valor como expressão.
		t.Run("atribuicao", func(t *testing.T) {
			program := manualValid(t, "idade = 20", "IDENTIFIER ASSIGN Expr forma um nó Assignment.")
			assignment := manualNode[*Assignment](t, program.Statements[0])
			if assignment.Name != "idade" || manualExpr[*NumberLiteral](t, assignment.Value).Raw != "20" {
				t.Fatalf("atribuição inesperada: %#v", assignment)
			}
		})

		// leia consome diretamente um identificador e não cria chamada com parênteses.
		t.Run("leia_idade", func(t *testing.T) {
			program := manualValid(t, "leia idade", "Leitura produz ReadStatement com nome e identidade canônica.")
			read := manualNode[*ReadStatement](t, program.Statements[0])
			if read.Name != "idade" || read.CanonicalName != "idade" {
				t.Fatalf("leitura inesperada: %#v", read)
			}
		})

		// Escreva aceita qualquer expressão primária: número, texto e valor lógico.
		t.Run("escreva/numero_texto_booleano", func(t *testing.T) {
			program := manualValid(t, "escreva 10\nescreva \"Olá\"\nescreva verdadeiro", "Cada linha produz ShowStatement com NumberLiteral, StringLiteral ou BooleanLiteral.")
			if manualExpr[*NumberLiteral](t, manualNode[*ShowStatement](t, program.Statements[0]).Expression).Raw != "10" {
				t.Fatal("literal numérico inesperado")
			}
			if manualExpr[*StringLiteral](t, manualNode[*ShowStatement](t, program.Statements[1]).Expression).Value != "Olá" {
				t.Fatal("literal de texto inesperado")
			}
			if !manualExpr[*BooleanLiteral](t, manualNode[*ShowStatement](t, program.Statements[2]).Expression).Value {
				t.Fatal("literal lógico inesperado")
			}
		})

		// Multiplicação pertence ao nível Produto, mais profundo que Soma.
		t.Run("expressoes/precedencia_soma_produto", func(t *testing.T) {
			program := manualValid(t, "escreva 2 + 3 * 4", "A raiz é PLUS; seu lado direito é STAR, portanto a multiplicação agrupa primeiro.")
			root := manualExpr[*BinaryExpression](t, manualNode[*ShowStatement](t, program.Statements[0]).Expression)
			if root.Operator.Type != TokenPlus || manualExpr[*BinaryExpression](t, root.Right).Operator.Type != TokenStar {
				t.Fatalf("precedência inesperada: %#v", root)
			}
		})

		// Parênteses mantêm um GroupingExpression visível na AST.
		t.Run("expressoes/agrupamento", func(t *testing.T) {
			program := manualValid(t, "escreva (2 + 3) * 4", "A raiz é STAR e o operando esquerdo preserva o agrupamento de 2 + 3.")
			root := manualExpr[*BinaryExpression](t, manualNode[*ShowStatement](t, program.Statements[0]).Expression)
			if root.Operator.Type != TokenStar {
				t.Fatalf("raiz = %s, esperado STAR", root.Operator.Type)
			}
			group := manualExpr[*GroupingExpression](t, root.Left)
			if manualExpr[*BinaryExpression](t, group.Expression).Operator.Type != TokenPlus {
				t.Fatal("agrupamento não contém soma")
			}
		})

		// Os loops das continuações constroem operações à esquerda para os dois operadores.
		t.Run("expressoes/associatividade_esquerda", func(t *testing.T) {
			program := manualValid(t, "escreva 10 - 3 - 2\nescreva 20 / 5 / 2", "Cada raiz binária tem outra operação do mesmo nível em Left.")
			subtract := manualExpr[*BinaryExpression](t, manualNode[*ShowStatement](t, program.Statements[0]).Expression)
			divide := manualExpr[*BinaryExpression](t, manualNode[*ShowStatement](t, program.Statements[1]).Expression)
			if subtract.Operator.Type != TokenMinus || manualExpr[*BinaryExpression](t, subtract.Left).Operator.Type != TokenMinus {
				t.Fatal("subtração não foi agrupada à esquerda")
			}
			if divide.Operator.Type != TokenSlash || manualExpr[*BinaryExpression](t, divide.Left).Operator.Type != TokenSlash {
				t.Fatal("divisão não foi agrupada à esquerda")
			}
		})

		// Prefixos unários agrupam antes de Produto, e e/ou aparecem em níveis inferiores.
		t.Run("expressoes/unarios_com_e_ou", func(t *testing.T) {
			program := manualValid(t, "escreva nao -idade ou +2 e falso", "A raiz OU contém à direita E; os operadores unários ficam nos operandos.")
			root := manualExpr[*BinaryExpression](t, manualNode[*ShowStatement](t, program.Statements[0]).Expression)
			if root.Operator.Type != TokenOu {
				t.Fatalf("raiz = %s, esperado OU", root.Operator.Type)
			}
			and := manualExpr[*BinaryExpression](t, root.Right)
			if and.Operator.Type != TokenE {
				t.Fatalf("operador à direita = %s, esperado E", and.Operator.Type)
			}
			left := manualExpr[*UnaryExpression](t, root.Left)
			if left.Operator.Type != TokenNao || manualExpr[*UnaryExpression](t, left.Operand).Operator.Type != TokenMinus {
				t.Fatal("cadeia nao - unário não preservada")
			}
			manualExpr[*UnaryExpression](t, and.Left) // +2 está no operando esquerdo de E.
		})

		// A gramática coloca NAO acima da comparação; aqui verificamos somente os agrupamentos sintáticos.
		t.Run("expressoes/nao_e_comparacao", func(t *testing.T) {
			program := manualValid(t, "escreva nao idade >= 18\nescreva nao (idade >= 18)", "No primeiro caso NAO é o lado esquerdo de GREATER_EQUAL; no segundo envolve GroupingExpression.")
			first := manualExpr[*BinaryExpression](t, manualNode[*ShowStatement](t, program.Statements[0]).Expression)
			if first.Operator.Type != TokenGreaterEqual || manualExpr[*UnaryExpression](t, first.Left).Operator.Type != TokenNao {
				t.Fatal("nao idade >= 18 não tem o agrupamento esperado")
			}
			second := manualExpr[*UnaryExpression](t, manualNode[*ShowStatement](t, program.Statements[1]).Expression)
			if second.Operator.Type != TokenNao || manualExpr[*GroupingExpression](t, second.Operand).Expression == nil {
				t.Fatal("nao (idade >= 18) não preservou o agrupamento")
			}
		})

		// A identidade canônica vem do lexer; a AST guarda também cada grafia original.
		t.Run("identificadores/unicode_composto_decomposto", func(t *testing.T) {
			composto := "média"
			decomposto := "me\u0301dia"
			source := "var " + composto + " = 1\n" + decomposto + " = " + composto
			program := manualValid(t, source, "Os nomes Unicode equivalentes compartilham CanonicalName, mas preservam Name como escrito.")
			declaration := manualNode[*VariableDeclaration](t, program.Statements[0])
			assignment := manualNode[*Assignment](t, program.Statements[1])
			reference := manualExpr[*IdentifierExpression](t, assignment.Value)
			if declaration.Name != composto || assignment.Name != decomposto || reference.Name != composto {
				t.Fatalf("grafias originais inesperadas: %#v %#v %#v", declaration, assignment, reference)
			}
			if declaration.CanonicalName != assignment.CanonicalName || declaration.CanonicalName != reference.CanonicalName {
				t.Fatal("identificadores equivalentes têm identidades canônicas diferentes")
			}
		})

		// Alternativas no mesmo nível viram ElseIfs e um bloco Else opcional.
		t.Run("decisoes/se_senao_se_senao", func(t *testing.T) {
			source := "se idade < 10:\n    escreva 1\nsenao se idade < 18:\n    escreva 2\nsenao:\n    escreva 3"
			program := manualValid(t, source, "IfStatement contém Then, uma cláusula ElseIf e o bloco Else.")
			decision := manualNode[*IfStatement](t, program.Statements[0])
			if len(decision.ElseIfs) != 1 || decision.Else == nil || len(decision.Then.Statements) != 1 {
				t.Fatalf("alternativas inesperadas: %#v", decision)
			}
			if manualExpr[*BinaryExpression](t, decision.ElseIfs[0].Condition).Operator.Type != TokenLess {
				t.Fatal("condição de senao se inesperada")
			}
		})

		// O senao interno fica ligado ao se mais próximo; as outras alternativas pertencem ao se externo.
		t.Run("decisoes/aninhadas_associacao_senao", func(t *testing.T) {
			source := "se verdadeiro:\n    se falso:\n        escreva 1\n    senao:\n        escreva 2\nsenao se verdadeiro:\n    escreva 3\nsenao:\n    escreva 4"
			program := manualValid(t, source, "O IfStatement interno possui Else; o externo possui ElseIf e Else próprios.")
			outer := manualNode[*IfStatement](t, program.Statements[0])
			inner := manualNode[*IfStatement](t, outer.Then.Statements[0])
			if inner.Else == nil || len(outer.ElseIfs) != 1 || outer.Else == nil {
				t.Fatalf("associação de senao inesperada: externo=%#v interno=%#v", outer, inner)
			}
		})

		// Os dois cabeçalhos de para mantêm limites como expressões sem avaliar direção ou valores.
		t.Run("repeticoes/para_crescente_decrescente", func(t *testing.T) {
			program := manualValid(t, "para i em 1..3:\n    escreva i\npara j em 3..1:\n    escreva j", "Cada ForStatement preserva contador, Start, End e bloco; o parser não calcula o sentido do laço.")
			up := manualNode[*ForStatement](t, program.Statements[0])
			down := manualNode[*ForStatement](t, program.Statements[1])
			if up.Iterator != "i" || manualExpr[*NumberLiteral](t, up.Start).Raw != "1" || manualExpr[*NumberLiteral](t, up.End).Raw != "3" {
				t.Fatal("intervalo crescente inesperado")
			}
			if down.Iterator != "j" || manualExpr[*NumberLiteral](t, down.Start).Raw != "3" || manualExpr[*NumberLiteral](t, down.End).Raw != "1" {
				t.Fatal("intervalo decrescente inesperado")
			}
		})

		// Enquanto guarda condição e corpo; não há avaliação nem limite de iterações no parser.
		t.Run("repeticoes/enquanto", func(t *testing.T) {
			program := manualValid(t, "enquanto idade <= 10:\n    escreva idade", "WhileStatement contém comparação e bloco indentado.")
			loop := manualNode[*WhileStatement](t, program.Statements[0])
			if manualExpr[*BinaryExpression](t, loop.Condition).Operator.Type != TokenLessEqual || len(loop.Body.Statements) != 1 {
				t.Fatalf("enquanto inesperado: %#v", loop)
			}
		})

		// Repita armazena o bloco primeiro e a condição final de enquanto separadamente.
		t.Run("repeticoes/repita_condicao_final", func(t *testing.T) {
			program := manualValid(t, "repita:\n    escreva tentativa\nenquanto tentativa <= 3", "RepeatStatement contém Body e Condition; a condição final não tem dois-pontos.")
			loop := manualNode[*RepeatStatement](t, program.Statements[0])
			if len(loop.Body.Statements) != 1 || manualExpr[*BinaryExpression](t, loop.Condition).Operator.Type != TokenLessEqual {
				t.Fatalf("repita inesperado: %#v", loop)
			}
		})

		// Pare dentro de um loop é reconhecido como comando sem análise de contexto.
		t.Run("pare/dentro_de_loop", func(t *testing.T) {
			program := manualValid(t, "enquanto verdadeiro:\n    pare", "O corpo de WhileStatement contém BreakStatement.")
			loop := manualNode[*WhileStatement](t, program.Statements[0])
			manualNode[*BreakStatement](t, loop.Body.Statements[0])
		})

		// Pare isolado também é sintaticamente válido; verificar o contexto é tarefa semântica.
		t.Run("pare/fora_de_loop_sintatico", func(t *testing.T) {
			program := manualValid(t, "pare", "A gramática aceita PARE como comando simples; nenhum diagnóstico semântico é produzido aqui.")
			manualNode[*BreakStatement](t, program.Statements[0])
		})

		// A string preserva sua grafia completa e também estrutura os trechos interpolados.
		t.Run("textos/interpolacao_estruturada", func(t *testing.T) {
			program := manualValid(t, "escreva \"Olá, $nome; resultado: ${1 + 2}\"", "StringLiteral preserva Value e Raw e separa texto, referência curta e expressão interpolada.")
			text := manualExpr[*StringLiteral](t, manualNode[*ShowStatement](t, program.Statements[0]).Expression)
			if text.Value != "Olá, $nome; resultado: ${1 + 2}" || text.Raw != `"Olá, $nome; resultado: ${1 + 2}"` {
				t.Fatalf("interpolação foi alterada: %#v", text)
			}
			if len(text.Parts) != 4 {
				t.Fatalf("partes da interpolação = %d, esperado 4: %#v", len(text.Parts), text.Parts)
			}
			identifier, ok := text.Parts[1].(*StringIdentifierPart)
			if !ok || identifier.Name != "nome" || identifier.CanonicalName != "nome" {
				t.Fatalf("referência curta inesperada: %#v", text.Parts[1])
			}
			expression, ok := text.Parts[3].(*StringExpressionPart)
			if !ok || expressionShape(expression.Expression) != "(+ 1 2)" {
				t.Fatalf("expressão interpolada inesperada: %#v", text.Parts[3])
			}
		})

		// O lexer emite NEWLINE para a última linha com código, mesmo sem quebra física.
		t.Run("linhas/ultima_sem_quebra_fisica", func(t *testing.T) {
			program := manualValid(t, "escreva 1\nescreva 2", "As duas linhas produzem ShowStatement; o lexer completa a última com NEWLINE.")
			if len(program.Statements) != 2 || manualExpr[*NumberLiteral](t, manualNode[*ShowStatement](t, program.Statements[1]).Expression).Raw != "2" {
				t.Fatalf("última linha não foi analisada: %#v", program)
			}
		})
	})

	t.Run("invalidos", func(t *testing.T) {
		// Sem expressão inicial, a declaração registra erro e o comando seguinte continua na AST.
		t.Run("declaracao/inicializador_ausente", func(t *testing.T) {
			program := manualInvalid(t, "var idade =", "expressão", "A produção ASSIGN Expr exige uma expressão após '='.", true)
			manualRecoveredShow(t, program, 1, "99")
		})

		// Escreva exige uma expressão e a recuperação mantém o próximo comando.
		t.Run("escreva/expressao_ausente", func(t *testing.T) {
			program := manualInvalid(t, "escreva", "expressão", "Exibicao deriva Expr, que não pode desaparecer neste contexto.", true)
			manualRecoveredShow(t, program, 1, "99")
		})

		// Leia exige um identificador simples após a palavra reservada.
		t.Run("leia/identificador_ausente", func(t *testing.T) {
			program := manualInvalid(t, "leia", "nome de variável", "A produção LEIA IDENTIFIER não aceita um argumento omitido.", true)
			manualRecoveredShow(t, program, 1, "99")
		})

		// Parênteses vazios não formam Primario, mas a linha seguinte é preservada.
		t.Run("expressoes/parenteses_vazios", func(t *testing.T) {
			program := manualInvalid(t, "escreva ()", "incompleta", "LEFT_PAREN Expr RIGHT_PAREN exige conteúdo entre os delimitadores.", true)
			manualRecoveredShow(t, program, 1, "99")
		})

		// Um agrupamento sem fechamento é inválido e não absorve o comando seguinte.
		t.Run("expressoes/parentese_de_fechamento_ausente", func(t *testing.T) {
			program := manualInvalid(t, "escreva (1 + 2", "fechar a expressão", "Primario exige RIGHT_PAREN para encerrar o agrupamento.", true)
			manualRecoveredShow(t, program, 1, "99")
		})

		// Uma operação binária não pode ficar sem o operando direito.
		t.Run("expressoes/operando_direito_ausente", func(t *testing.T) {
			program := manualInvalid(t, "escreva 1 +", "operando à direita", "SomaResto introduz Produto depois de PLUS.", true)
			manualRecoveredShow(t, program, 1, "99")
		})

		// As cinco formas com agrupamento vazio verificam propagação nil em Soma, Produto, Comparacao, Conjuncao e Ou.
		for _, example := range []struct {
			name   string
			source string
		}{
			{"mais", "escreva () + 1"},
			{"vezes", "escreva () * 2"},
			{"igual", "escreva () == 2"},
			{"e", "escreva () e verdadeiro"},
			{"ou", "escreva () ou falso"},
		} {
			example := example
			t.Run("expressoes/parenteses_vazios_mais_"+example.name, func(t *testing.T) {
				program := manualInvalid(t, example.source, "incompleta", "O operando esquerdo ausente se propaga; nenhuma operação parcial é construída.", true)
				show := manualNode[*ShowStatement](t, program.Statements[0])
				if show.Expression != nil {
					t.Fatalf("expressão inválida virou AST %s", manualAST(program))
				}
				manualRecoveredShow(t, program, 1, "99")
			})
		}

		// O caso no bloco interno também verifica que a recuperação deixa DEDENT para os blocos donos.
		t.Run("recuperacao/expressao_invalida_em_bloco_preserva_dedent", func(t *testing.T) {
			source := "se verdadeiro:\n    escreva () * 2\nescreva 99"
			program := manualInvalid(t, source, "incompleta", "O erro interno encerra a linha, depois o bloco consome seu DEDENT e o comando externo permanece.", false)
			if len(program.Statements) != 2 {
				t.Fatalf("esperados se e escreva posterior, obtidos %s", manualAST(program))
			}
			decision := manualNode[*IfStatement](t, program.Statements[0])
			if len(decision.Then.Statements) != 1 || manualNode[*ShowStatement](t, decision.Then.Statements[0]).Expression != nil {
				t.Fatalf("bloco parcial inesperado: %s", manualAST(program))
			}
			manualRecoveredShow(t, program, 1, "99")
		})

		// Uma segunda comparação no mesmo nível não pertence à produção opcional única.
		t.Run("expressoes/comparacao_encadeada", func(t *testing.T) {
			program := manualInvalid(t, "escreva 1 < idade < 18", "Comparações encadeadas", "ComparacaoOpcional aceita no máximo um Comparador; o diagnóstico recomenda duas comparações completas com e.", true)
			comparison := manualExpr[*BinaryExpression](t, manualNode[*ShowStatement](t, program.Statements[0]).Expression)
			if comparison.Operator.Type != TokenLess || manualExpr[*IdentifierExpression](t, comparison.Right).Name != "idade" {
				t.Fatalf("AST parcial de comparação inesperada: %s", manualAST(program))
			}
			manualRecoveredShow(t, program, 1, "99")
		})

		// O cabeçalho de decisão precisa dos dois-pontos que iniciam Bloco.
		t.Run("decisoes/dois_pontos_ausentes", func(t *testing.T) {
			program := manualInvalid(t, "se verdadeiro\n    pare", "':'", "Bloco começa com COLON seguido por NEWLINE e INDENT.", true)
			manualRecoveredShow(t, program, 1, "99")
		})

		// Sem linha indentada não existe bloco; o parser ainda lê o comando posterior.
		t.Run("blocos/bloco_ausente", func(t *testing.T) {
			program := manualInvalid(t, "se verdadeiro:", "bloco indentado", "Bloco requer pelo menos um comando depois de INDENT.", true)
			manualRecoveredShow(t, program, 1, "99")
		})

		// Para precisa das duas extremidades do intervalo inclusivo.
		t.Run("para/intervalo_incompleto", func(t *testing.T) {
			program := manualInvalid(t, "para i em 1..:\n    pare", "intervalo", "A produção Para requer Expr depois de RANGE antes do cabeçalho de bloco.", true)
			manualRecoveredShow(t, program, 1, "99")
		})

		// Repita fecha sua forma somente depois de ENQUANTO e da condição final.
		t.Run("repita/enquanto_final_ausente", func(t *testing.T) {
			program := manualInvalid(t, "repita:\n    pare", "enquanto", "Repita exige a palavra ENQUANTO depois do DEDENT do corpo.", true)
			manualRecoveredShow(t, program, 1, "99")
		})

		// Um literal não termina sozinho um comando se ainda há tokens antes de NEWLINE.
		t.Run("expressoes/continuacao_inesperada", func(t *testing.T) {
			program := manualInvalid(t, "escreva 1 2", "após o comando", "O chamador de Expr exige o limite NEWLINE depois da expressão completa.", true)
			manualRecoveredShow(t, program, 1, "99")
		})
	})
}

// manualValid roda as duas etapas e registra a entrada, os tokens e a AST para estudo com -v.
func manualValid(t *testing.T, source, explanation string) *Program {
	t.Helper()
	program, tokens, lexerDiagnostics, parserDiagnostics := manualParse(t, source)
	if len(lexerDiagnostics) != 0 {
		t.Fatalf("exemplo esperado válido tem diagnósticos léxicos: %#v", lexerDiagnostics)
	}
	if len(parserDiagnostics) != 0 || !program.Valid {
		t.Fatalf("exemplo esperado válido foi rejeitado: valid=%t diagnósticos=%#v", program.Valid, parserDiagnostics)
	}
	t.Logf("Aceito: %s\nEntrada:\n%s\nTokens:\n%s\nDiagnósticos: nenhum\nAST:\n%s", explanation, manualSource(source), manualTokens(tokens), manualAST(program))
	return program
}

// manualInvalid garante que um exemplo léxico válido foi rejeitado sintaticamente.
// Se recovery for true, acrescenta escreva 99 e verifica o comando que veio depois do erro.
func manualInvalid(t *testing.T, source, diagnosticPart, explanation string, recovery bool) *Program {
	t.Helper()
	if recovery {
		source += "\nescreva 99"
	}
	program, tokens, lexerDiagnostics, parserDiagnostics := manualParse(t, source)
	if len(lexerDiagnostics) != 0 {
		t.Fatalf("o exemplo deve chegar ao parser sem erro léxico: %#v", lexerDiagnostics)
	}
	if len(parserDiagnostics) == 0 || program.Valid {
		t.Fatalf("exemplo inválido foi aceito: valid=%t", program.Valid)
	}
	if !manualHasDiagnostic(parserDiagnostics, diagnosticPart) {
		t.Fatalf("diagnósticos %#v não contêm %q", parserDiagnostics, diagnosticPart)
	}
	t.Logf("Rejeitado: %s\nEntrada:\n%s\nTokens:\n%s\nDiagnósticos:\n%s\nAST parcial:\n%s", explanation, manualSource(source), manualTokens(tokens), manualDiagnostics(parserDiagnostics), manualAST(program))
	return program
}

func manualParse(t *testing.T, source string) (*Program, []Token, []Diagnostic, []Diagnostic) {
	t.Helper()
	tokens, lexerDiagnostics := Lex(source)
	if len(lexerDiagnostics) != 0 {
		return nil, tokens, lexerDiagnostics, nil
	}
	program, parserDiagnostics := Parse(tokens)
	return program, tokens, lexerDiagnostics, parserDiagnostics
}

func manualRecoveredShow(t *testing.T, program *Program, index int, want string) {
	t.Helper()
	if index >= len(program.Statements) {
		t.Fatalf("comando válido posterior não está na AST: %s", manualAST(program))
	}
	show := manualNode[*ShowStatement](t, program.Statements[index])
	if manualExpr[*NumberLiteral](t, show.Expression).Raw != want {
		t.Fatalf("comando posterior inesperado: %s", manualAST(program))
	}
}

func manualNode[T Statement](t *testing.T, statement Statement) T {
	t.Helper()
	node, ok := statement.(T)
	if !ok {
		t.Fatalf("nó de comando = %T, tipo esperado diferente", statement)
	}
	return node
}

func manualExpr[T Expression](t *testing.T, expression Expression) T {
	t.Helper()
	node, ok := expression.(T)
	if !ok {
		t.Fatalf("nó de expressão = %T, tipo esperado diferente", expression)
	}
	return node
}

func manualHasDiagnostic(diagnostics []Diagnostic, part string) bool {
	for _, diagnostic := range diagnostics {
		if strings.Contains(diagnostic.Message, part) {
			return true
		}
	}
	return false
}

func manualSource(source string) string { return "```caminho\n" + source + "\n```" }

func manualTokens(tokens []Token) string {
	var lines []string
	for _, token := range tokens {
		if token.Canonical != "" {
			lines = append(lines, fmt.Sprintf("%s lexema=%q canônico=%q posição=%d:%d", token.Type, token.Lexeme, token.Canonical, token.Line, token.Column))
			continue
		}
		lines = append(lines, fmt.Sprintf("%s lexema=%q posição=%d:%d", token.Type, token.Lexeme, token.Line, token.Column))
	}
	return strings.Join(lines, "\n")
}

func manualDiagnostics(diagnostics []Diagnostic) string {
	var lines []string
	for _, diagnostic := range diagnostics {
		lines = append(lines, diagnostic.Error())
	}
	return strings.Join(lines, "\n")
}

func manualAST(program *Program) string {
	if program == nil {
		return "<sem AST: erro léxico>"
	}
	lines := []string{fmt.Sprintf("Program(valid=%t)", program.Valid)}
	for _, statement := range program.Statements {
		manualAppendStatement(&lines, statement, "  ")
	}
	return strings.Join(lines, "\n")
}

func manualAppendStatement(lines *[]string, statement Statement, indent string) {
	switch node := statement.(type) {
	case *VariableDeclaration:
		*lines = append(*lines, fmt.Sprintf("%sVariableDeclaration(name=%q canonical=%q)", indent, node.Name, node.CanonicalName))
		if node.Type != nil {
			*lines = append(*lines, fmt.Sprintf("%s  TypeAnnotation(%s)", indent, node.Type.Name))
		}
		manualAppendExpression(lines, node.Initializer, indent+"  initializer: ")
	case *Assignment:
		*lines = append(*lines, fmt.Sprintf("%sAssignment(name=%q canonical=%q)", indent, node.Name, node.CanonicalName))
		manualAppendExpression(lines, node.Value, indent+"  value: ")
	case *ReadStatement:
		*lines = append(*lines, fmt.Sprintf("%sReadStatement(name=%q canonical=%q)", indent, node.Name, node.CanonicalName))
	case *ShowStatement:
		*lines = append(*lines, indent+"ShowStatement")
		manualAppendExpression(lines, node.Expression, indent+"  ")
	case *IfStatement:
		*lines = append(*lines, indent+"IfStatement")
		manualAppendExpression(lines, node.Condition, indent+"  condition: ")
		manualAppendBlock(lines, "then", node.Then, indent+"  ")
		for _, clause := range node.ElseIfs {
			*lines = append(*lines, indent+"  ElseIfClause")
			manualAppendExpression(lines, clause.Condition, indent+"    condition: ")
			manualAppendBlock(lines, "body", clause.Body, indent+"    ")
		}
		manualAppendBlock(lines, "else", node.Else, indent+"  ")
	case *ForStatement:
		*lines = append(*lines, fmt.Sprintf("%sForStatement(iterator=%q canonical=%q)", indent, node.Iterator, node.IteratorCanonical))
		manualAppendExpression(lines, node.Start, indent+"  start: ")
		manualAppendExpression(lines, node.End, indent+"  end: ")
		manualAppendBlock(lines, "body", node.Body, indent+"  ")
	case *WhileStatement:
		*lines = append(*lines, indent+"WhileStatement")
		manualAppendExpression(lines, node.Condition, indent+"  condition: ")
		manualAppendBlock(lines, "body", node.Body, indent+"  ")
	case *RepeatStatement:
		*lines = append(*lines, indent+"RepeatStatement")
		manualAppendBlock(lines, "body", node.Body, indent+"  ")
		manualAppendExpression(lines, node.Condition, indent+"  condition: ")
	case *BreakStatement:
		*lines = append(*lines, indent+"BreakStatement")
	default:
		*lines = append(*lines, fmt.Sprintf("%s<command %T>", indent, statement))
	}
}

func manualAppendBlock(lines *[]string, label string, block *Block, indent string) {
	if block == nil {
		*lines = append(*lines, indent+label+": <nil>")
		return
	}
	*lines = append(*lines, fmt.Sprintf("%s%s: Block(comandos=%d)", indent, label, len(block.Statements)))
	for _, statement := range block.Statements {
		manualAppendStatement(lines, statement, indent+"  ")
	}
}

func manualAppendExpression(lines *[]string, expression Expression, prefix string) {
	switch node := expression.(type) {
	case nil:
		*lines = append(*lines, prefix+"<nil>")
	case *NumberLiteral:
		*lines = append(*lines, prefix+fmt.Sprintf("NumberLiteral(raw=%q)", node.Raw))
	case *StringLiteral:
		*lines = append(*lines, prefix+fmt.Sprintf("StringLiteral(value=%q raw=%q parts=%d)", node.Value, node.Raw, len(node.Parts)))
		for _, part := range node.Parts {
			switch part := part.(type) {
			case *StringTextPart:
				*lines = append(*lines, prefix+"  "+fmt.Sprintf("StringTextPart(value=%q)", part.Value))
			case *StringIdentifierPart:
				*lines = append(*lines, prefix+"  "+fmt.Sprintf("StringIdentifierPart(name=%q canonical=%q raw=%q)", part.Name, part.CanonicalName, part.Raw))
			case *StringExpressionPart:
				*lines = append(*lines, prefix+"  "+fmt.Sprintf("StringExpressionPart(raw=%q)", part.Raw))
				manualAppendExpression(lines, part.Expression, prefix+"    expression: ")
			default:
				*lines = append(*lines, prefix+fmt.Sprintf("  <string part %T>", part))
			}
		}
	case *BooleanLiteral:
		*lines = append(*lines, prefix+fmt.Sprintf("BooleanLiteral(value=%t)", node.Value))
	case *IdentifierExpression:
		*lines = append(*lines, prefix+fmt.Sprintf("IdentifierExpression(name=%q canonical=%q)", node.Name, node.CanonicalName))
	case *UnaryExpression:
		*lines = append(*lines, prefix+fmt.Sprintf("UnaryExpression(operator=%s)", node.Operator.Type))
		manualAppendExpression(lines, node.Operand, prefix+"  operand: ")
	case *BinaryExpression:
		*lines = append(*lines, prefix+fmt.Sprintf("BinaryExpression(operator=%s)", node.Operator.Type))
		manualAppendExpression(lines, node.Left, prefix+"  left: ")
		manualAppendExpression(lines, node.Right, prefix+"  right: ")
	case *GroupingExpression:
		*lines = append(*lines, prefix+"GroupingExpression")
		manualAppendExpression(lines, node.Expression, prefix+"  expression: ")
	default:
		*lines = append(*lines, prefix+fmt.Sprintf("<expression %T>", expression))
	}
}
