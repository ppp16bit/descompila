package language

var (
	hintIndentation = DiagnosticHint{
		Code:    "inconsistent_indentation",
		Message: "Alinhe os comandos que pertencem ao mesmo grupo. Quando sair dele, volte à posição da linha anterior. Use espaços para manter o alinhamento.",
		Example: "se verdadeiro:\n    escreva 1\n    escreva 2\nescreva 3",
	}
	hintUnclosedText = DiagnosticHint{
		Code:    "unterminated_string",
		Message: "Feche o texto com aspas duplas na mesma linha em que ele começa.",
		Example: `escreva "Olá!"`,
	}
	hintExclamation = DiagnosticHint{
		Code:    "standalone_exclamation",
		Message: "Use != para comparar se dois valores são diferentes. Para inverter um valor lógico, escreva nao antes dele.",
		Example: "escreva 1 != 2\nescreva nao verdadeiro",
	}
	hintDot = DiagnosticHint{
		Code:    "standalone_dot",
		Message: "Em números decimais, coloque dígitos dos dois lados do ponto. Para indicar um intervalo de para, use dois pontos consecutivos, como em 1..3.",
		Example: "escreva 1.5",
	}
	hintUnknownSymbol = DiagnosticHint{
		Code:    "unknown_symbol",
		Message: "Remova ou substitua o símbolo destacado. Para exibir o símbolo como parte de um texto, coloque-o entre aspas duplas.",
		Example: `escreva "Símbolo @"`,
	}
	hintInvisibleCharacter = DiagnosticHint{
		Code:    "invisible_character",
		Message: "Apague o caractere invisível destacado. Se ele separava duas palavras, digite um espaço comum no lugar.",
	}
	hintInvalidUTF8 = DiagnosticHint{
		Code:    "invalid_utf8",
		Message: "Apague e digite novamente o caractere marcado. Se o código veio de um arquivo, tente salvá-lo novamente em um editor de texto.",
	}
	hintUnexpectedIndent = DiagnosticHint{
		Code:    "unexpected_indentation",
		Message: "Aumente o recuo somente ao entrar no bloco de um cabeçalho que termina em dois-pontos. Se o comando pertence ao mesmo bloco dos anteriores, alinhe-o a eles.",
		Example: "se verdadeiro:\n    escreva 1\nescreva 2",
	}
	hintIndentedBlock = DiagnosticHint{
		Code:    "missing_indented_block",
		Message: "Depois do cabeçalho, comece uma nova linha e escreva pelo menos um comando mais recuado que ele. Comandos do mesmo bloco ficam alinhados.",
		Example: "se verdadeiro:\n    escreva 1",
	}
	hintElse = DiagnosticHint{
		Code:    "orphaned_else",
		Message: "Coloque senao logo após o bloco do se correspondente e use o mesmo recuo do cabeçalho se.",
		Example: "se falso:\n    escreva 1\nsenao:\n    escreva 2",
	}
	hintCommandStart = DiagnosticHint{
		Code:    "unexpected_command_start",
		Message: "Confira o começo desta linha. Para mostrar um valor ou resultado, comece com escreva.",
		Example: "escreva 2 + 3",
	}
	hintCommandEnd = DiagnosticHint{
		Code:    "unexpected_command_end",
		Message: "Escreva um comando por linha. Se os dois valores fazem parte da mesma conta, confira se há um sinal entre eles.",
		Example: "escreva 1\nescreva 2",
	}
	hintVariableName = DiagnosticHint{
		Code:    "missing_variable_name",
		Message: "Depois de var, escreva um nome que comece com uma letra ou sublinhado. Escolha um nome diferente das palavras reservadas, como se ou para.",
		Example: "var idade = 12",
	}
	hintAssignmentEquals = DiagnosticHint{
		Code:    "missing_assignment_equals",
		Message: "Use = entre o nome da variável e o valor que deseja guardar nela. Para testar igualdade em uma condição, use ==.",
		Example: "var pontos = 0\npontos = 3",
	}
	hintAssignmentValue = DiagnosticHint{
		Code:    "missing_assignment_value",
		Message: "Depois de =, escreva o valor ou cálculo que deseja guardar na variável.",
		Example: "var total = 2 + 3",
	}
	hintTypeName = DiagnosticHint{
		Code:    "invalid_type_name",
		Message: "Escolha numero para números, texto para palavras ou logico para verdadeiro e falso.",
		Example: "var idade: numero = 12",
	}
	hintReadTarget = DiagnosticHint{
		Code:    "missing_read_variable",
		Message: "Depois de leia, escreva o nome de uma variável declarada que vai guardar a entrada.",
		Example: "var nome: texto\nleia nome",
	}
	hintShowValue = DiagnosticHint{
		Code:    "missing_output_value",
		Message: "Depois de escreva, indique o que deseja mostrar: um texto entre aspas, um número, uma variável ou um cálculo.",
		Example: `escreva "Olá!"`,
	}
	hintForIterator = DiagnosticHint{
		Code:    "missing_for_iterator",
		Message: "Depois de para, dê um nome ao contador. Ele recebe automaticamente cada número do intervalo.",
		Example: "para i em 1..3:\n    escreva i",
	}
	hintForRange = DiagnosticHint{
		Code:    "incomplete_for_range",
		Message: "Escreva em depois do nome do contador e separe o início e o fim do intervalo com dois pontos consecutivos (..).",
		Example: "para i em 1..3:\n    escreva i",
	}
	hintRepeatCondition = DiagnosticHint{
		Code:    "missing_repeat_condition",
		Message: "Depois dos comandos recuados de repita, volte ao recuo de repita e escreva enquanto seguido de uma condição.",
		Example: "repita:\n    escreva 1\nenquanto falso",
	}
	hintCondition = DiagnosticHint{
		Code:    "missing_condition",
		Message: "Escreva uma condição que possa ser verdadeira ou falsa. Você pode comparar dois números, por exemplo.",
		Example: "se 10 >= 2:\n    escreva 1",
	}
	hintBlockColon = DiagnosticHint{
		Code:    "missing_block_colon",
		Message: "Coloque dois-pontos (:) no fim do cabeçalho, antes do comentário se houver. Na linha seguinte, recue os comandos do bloco.",
		Example: "se 11 >= 10:\n    escreva \"Pode participar\"",
	}
	hintParentheses = DiagnosticHint{
		Code:    "incomplete_parentheses",
		Message: "Coloque um valor ou cálculo depois de ( e feche com ).",
		Example: "escreva (2 + 3)",
	}
	hintUnaryOperand = DiagnosticHint{
		Code:    "missing_unary_operand",
		Message: "Falta um valor depois deste sinal. Use um número após + ou - e verdadeiro ou falso após nao.",
		Example: "escreva -3\nescreva nao falso",
	}
	hintBinaryOperand = DiagnosticHint{
		Code:    "missing_binary_operand",
		Message: "Coloque um valor de cada lado deste sinal.",
		Example: "escreva 2 + 3",
	}
	hintChainedComparison = DiagnosticHint{
		Code:    "chained_comparison",
		Message: "Separe a condição em duas comparações completas. Repita o valor do meio e ligue as comparações com e.",
		Example: "escreva 1 < 10 e 10 < 18",
	}
	hintUnexpectedExpression = DiagnosticHint{
		Code:    "unexpected_expression_token",
		Message: "Confira os valores e sinais desta linha. Se usou parênteses, veja se cada ( tem um ) correspondente.",
		Example: "escreva (2 + 3) * 4",
	}
	hintInterpolationComment = DiagnosticHint{
		Code:    "comment_inside_interpolation",
		Message: "Mova o comentário para uma linha com # fora do texto ou para depois das aspas que fecham o texto.",
		Example: `escreva "Total: ${2 + 3}" # Mostra o total`,
	}
	hintInterpolationClose = DiagnosticHint{
		Code:    "unclosed_interpolation",
		Message: "Feche a parte que começa com ${ usando } antes das aspas finais do texto.",
		Example: `escreva "Total: ${2 + 3}"`,
	}
	hintNestedInterpolation = DiagnosticHint{
		Code:    "nested_interpolation",
		Message: "Coloque apenas um cálculo entre ${ e }. Se precisar de outro cálculo, guarde o primeiro resultado em uma variável.",
		Example: "var total = 2 + 3\nescreva \"Total em dobro: ${total * 2}\"",
	}
	hintInterpolationName = DiagnosticHint{
		Code:    "invalid_interpolation_name",
		Message: "Depois de $, escreva o nome de uma variável. Para mostrar o resultado de uma conta dentro do texto, coloque a conta entre ${ e }.",
		Example: "var nome = \"Ana\"\nescreva \"Olá, $nome\"",
	}
	hintInterpolationValue = DiagnosticHint{
		Code:    "invalid_interpolation_expression",
		Message: "Entre ${ e }, escreva um valor ou cálculo, como uma soma. Deixe comandos e comentários fora dessa parte.",
		Example: `escreva "Total: ${2 + 3}"`,
	}
	hintInterpolationSymbol = DiagnosticHint{
		Code:    "invalid_interpolation_symbol",
		Message: "Revise o símbolo marcado entre ${ e }. Para mostrá-lo como texto, coloque-o depois de }, ainda dentro das aspas.",
		Example: `escreva "Pontos: ${2 + 3} ★"`,
	}
	hintCollectionIndex = DiagnosticHint{
		Code:    "collection_index",
		Message: "A primeira posição é 0. Para percorrer um vetor inteiro, pare uma posição antes do seu tamanho.",
		Example: "para i em 0..tamanho(notas) - 1:\n    escreva notas[i]",
	}
	hintEmptyCell = DiagnosticHint{
		Code:    "empty_collection_cell",
		Message: "Guarde um valor nessa posição antes de consultá-la. Cada posição recebe seu próprio valor.",
		Example: "var notas[2]: numero\nnotas[0] = 8\nescreva notas[0]",
	}
	hintBreakOutsideLoop = DiagnosticHint{
		Code:    "break_outside_loop",
		Message: "Para interromper uma repetição, use pare dentro de para, enquanto ou repita. Se a linha não faz parte de uma repetição, remova pare.",
		Example: "para i em 1..3:\n    se i == 2:\n        pare",
	}
	hintDeclarationValue = DiagnosticHint{
		Code:    "missing_variable_type_or_value",
		Message: "Dê um valor à variável com = ou indique se ela guardará numero, texto ou logico após os dois-pontos. Dê um valor antes de usá-la.",
		Example: "var idade = 12",
	}
	hintRedeclaredVariable = DiagnosticHint{
		Code:    "redeclared_variable",
		Message: "Se a intenção é atualizar a variável que já existe, use o nome seguido de = sem repetir var. Para criar outra variável, escolha um nome diferente.",
		Example: "idade = 13",
	}
	hintRedeclaredIterator = DiagnosticHint{
		Code:    "redeclared_for_iterator",
		Message: "Dê ao contador de para um nome diferente dos nomes de variáveis que já existem neste bloco ou nos blocos externos.",
		Example: "var i = 0\npara passo em 1..3:\n    escreva passo",
	}
	hintIteratorAssignment = DiagnosticHint{
		Code:    "assignment_to_for_iterator",
		Message: "O laço atualiza o contador sozinho. Para guardar um cálculo com o contador, atribua o resultado a outra variável.",
		Example: "para i em 1..3:\n    var dobro = i * 2\n    escreva dobro",
	}
	hintReadIterator = DiagnosticHint{
		Code:    "read_into_for_iterator",
		Message: "Leia a entrada em outra variável. O laço atualiza o contador conforme o intervalo.",
		Example: "var valor: numero\npara i em 1..3:\n    leia valor\n    escreva valor",
	}
	hintReadType = DiagnosticHint{
		Code:    "read_without_variable_type",
		Message: "Antes de usar leia, indique se a variável guardará numero, texto ou logico.",
		Example: "var idade: numero\nleia idade",
	}
)
