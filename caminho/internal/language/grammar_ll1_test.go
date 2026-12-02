package language

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

type grammarSymbol string
type symbolSet map[grammarSymbol]bool
type grammar map[grammarSymbol][][]grammarSymbol

const (
	ntProgram            grammarSymbol = "Programa"
	ntList               grammarSymbol = "Lista"
	ntCommand            grammarSymbol = "Comando"
	ntSimple             grammarSymbol = "Simples"
	ntDeclaration        grammarSymbol = "Declaracao"
	ntOptionalType       grammarSymbol = "TipoOpcional"
	ntType               grammarSymbol = "Tipo"
	ntInitializer        grammarSymbol = "Inicializador"
	ntAssignment         grammarSymbol = "Atribuicao"
	ntRead               grammarSymbol = "Leitura"
	ntShow               grammarSymbol = "Exibicao"
	ntBlock              grammarSymbol = "Bloco"
	ntDecision           grammarSymbol = "Decisao"
	ntAlternative        grammarSymbol = "Alternativa"
	ntAfterElse          grammarSymbol = "DepoisSenao"
	ntFor                grammarSymbol = "Para"
	ntWhile              grammarSymbol = "Enquanto"
	ntRepeat             grammarSymbol = "Repita"
	ntExpression         grammarSymbol = "Expr"
	ntOrTail             grammarSymbol = "OuResto"
	ntConjunction        grammarSymbol = "Conjuncao"
	ntAndTail            grammarSymbol = "EResto"
	ntComparison         grammarSymbol = "Comparacao"
	ntOptionalComparison grammarSymbol = "ComparacaoOpcional"
	ntComparator         grammarSymbol = "Comparador"
	ntSum                grammarSymbol = "Soma"
	ntSumTail            grammarSymbol = "SomaResto"
	ntProduct            grammarSymbol = "Produto"
	ntProductTail        grammarSymbol = "ProdutoResto"
	ntUnary              grammarSymbol = "Unario"
	ntPrimary            grammarSymbol = "Primario"
)

// TestProposedGrammarIsLL1 is the reproducible grammar check used by the
// parser documentation. It computes nullable, FIRST, FOLLOW, and every table
// selection instead of relying on hand-maintained claims.
func TestProposedGrammarIsLL1(t *testing.T) {
	g := caminhoGrammar()
	nullable := computeNullable(g)
	first := computeFirst(g, nullable)
	follow := computeFollow(g, nullable, first, ntProgram, terminal(TokenEOF))
	for _, nonterminal := range sortedGrammarNonterminals(g) {
		t.Logf(
			"%-20s nullable=%-5t FIRST={%s} FOLLOW={%s}",
			nonterminal,
			nullable[nonterminal],
			strings.Join(sortedSymbols(first[nonterminal]), ", "),
			strings.Join(sortedSymbols(follow[nonterminal]), ", "),
		)
	}

	wantNullable := symbolSet{
		ntList: true, ntOptionalType: true, ntInitializer: true,
		"Indices": true, "Argumentos": true, "MaisValores": true, "Sufixo": true, "Parametros": true, "MaisParametros": true, "Resultado": true, "ValorRetorno": true, "MaisCasos": true, "OutroOpcional": true, "Conteudo": true, "OutrasLinhas": true,
		ntAlternative: true, ntOrTail: true, ntAndTail: true,
		ntOptionalComparison: true, ntSumTail: true, ntProductTail: true,
	}
	assertSymbolSetEqual(t, "nullable", nullable, wantNullable)

	assertSetContainsExactly(t, "FIRST(Comando)", first[ntCommand],
		terminal(TokenVar), terminal(TokenIdentifier), terminal(TokenLeia),
		terminal(TokenEscreva), terminal(TokenPare), terminal(TokenSe),
		terminal(TokenPara), terminal(TokenEnquanto), terminal(TokenRepita), terminal(TokenFuncao), terminal(TokenEscolha), terminal(TokenRetorne))
	assertSetContainsExactly(t, "FOLLOW(Lista)", follow[ntList],
		terminal(TokenEOF), terminal(TokenDedent))
	assertSetContainsExactly(t, "FOLLOW(Expr)", follow[ntExpression],
		terminal(TokenNewline), terminal(TokenColon), terminal(TokenRange),
		terminal(TokenRightParen), terminal(TokenRightBracket), terminal(TokenRightBrace), terminal(TokenComma))

	table := make(map[grammarSymbol]map[grammarSymbol]int)
	for nonterminal, productions := range g {
		table[nonterminal] = make(map[grammarSymbol]int)
		for productionIndex, production := range productions {
			selection, sequenceNullable := firstOfSequence(production, g, nullable, first)
			if sequenceNullable {
				addSet(selection, follow[nonterminal])
			}
			for lookahead := range selection {
				if previous, exists := table[nonterminal][lookahead]; exists && previous != productionIndex {
					t.Fatalf(
						"LL(1) conflict at M[%s, %s]: productions %d and %d",
						nonterminal,
						lookahead,
						previous,
						productionIndex,
					)
				}
				table[nonterminal][lookahead] = productionIndex
			}
		}
	}

	// Directed checks protect the one-lookahead choices most relevant to the
	// hand-written parser and its epsilon alternatives.
	assertTableChoice(t, table, ntCommand, terminal(TokenVar), 0)
	assertTableChoice(t, table, ntCommand, terminal(TokenIdentifier), 0)
	assertTableChoice(t, table, ntCommand, terminal(TokenSe), 1)
	assertTableChoice(t, table, ntCommand, terminal(TokenRepita), 4)
	assertTableChoice(t, table, ntAlternative, terminal(TokenSenao), 0)
	assertTableChoice(t, table, ntAlternative, terminal(TokenEOF), 1)
	assertTableChoice(t, table, ntAfterElse, terminal(TokenSe), 0)
	assertTableChoice(t, table, ntAfterElse, terminal(TokenColon), 1)
	assertTableChoice(t, table, ntOptionalComparison, terminal(TokenLess), 0)
	assertTableChoice(t, table, ntOptionalComparison, terminal(TokenE), 1)
	assertTableChoice(t, table, ntSumTail, terminal(TokenPlus), 0)
	assertTableChoice(t, table, ntSumTail, terminal(TokenMinus), 1)
	assertTableChoice(t, table, ntSumTail, terminal(TokenNewline), 2)
	assertTableChoice(t, table, ntUnary, terminal(TokenNao), 0)
	assertTableChoice(t, table, ntUnary, terminal(TokenPlus), 1)
	assertTableChoice(t, table, ntUnary, terminal(TokenNumber), 3)
}

func caminhoGrammar() grammar {
	return grammar{
		"Indices":        {{"LEFT_BRACKET", ntExpression, "RIGHT_BRACKET", "Indices"}, {}},
		"Alvo":           {{"Chamada"}, {"Indices", "ASSIGN", ntExpression}},
		"ValorInicial":   {{"Colecao"}, {ntExpression}},
		"Colecao":        {{"LEFT_BRACE", "Conteudo", "RIGHT_BRACE"}},
		"Conteudo":       {{"Linha", "OutrasLinhas"}, {"Argumentos"}},
		"Linha":          {{"LEFT_BRACE", "Argumentos", "RIGHT_BRACE"}},
		"OutrasLinhas":   {{"COMMA", "Linha", "OutrasLinhas"}, {}},
		"Chamada":        {{"LEFT_PAREN", "Argumentos", "RIGHT_PAREN"}},
		"Argumentos":     {{ntExpression, "MaisValores"}, {}},
		"MaisValores":    {{"COMMA", ntExpression, "MaisValores"}, {}},
		"Sufixo":         {{"Chamada"}, {"Indices"}},
		"Funcao":         {{"FUNCAO", "IDENTIFIER", "LEFT_PAREN", "Parametros", "RIGHT_PAREN", "Resultado", ntBlock}},
		"Parametros":     {{"Parametro", "MaisParametros"}, {}},
		"Parametro":      {{ntType, "COLON", "IDENTIFIER"}},
		"MaisParametros": {{"COMMA", "Parametro", "MaisParametros"}, {}},
		"Resultado":      {{"COMO", ntType}, {}},
		"ValorRetorno":   {{ntExpression}, {}},
		"Escolha":        {{"ESCOLHA", ntExpression, "COLON", "NEWLINE", "INDENT", "Caso", "MaisCasos", "OutroOpcional", "DEDENT"}},
		"Caso":           {{"CASO", "Literal", ntBlock}},
		"Literal":        {{"NUMBER"}, {"PLUS", "NUMBER"}, {"MINUS", "NUMBER"}, {"STRING"}, {"VERDADEIRO"}, {"FALSO"}},
		"MaisCasos":      {{"Caso", "MaisCasos"}, {}},
		"OutroOpcional":  {{"OUTRO", ntBlock}, {}},
		ntProgram:        {{ntList, terminal(TokenEOF)}},
		ntList: {
			{ntCommand, ntList},
			{},
		},
		ntCommand: {
			{ntSimple, terminal(TokenNewline)},
			{ntDecision},
			{ntFor},
			{ntWhile},
			{ntRepeat}, {"Escolha"}, {"Funcao"},
		},
		ntSimple: {
			{ntDeclaration},
			{ntAssignment},
			{ntRead},
			{ntShow},
			{terminal(TokenPare)}, {terminal(TokenRetorne), "ValorRetorno"},
		},
		ntDeclaration: {{terminal(TokenVar), terminal(TokenIdentifier), "Indices", ntOptionalType, ntInitializer}},
		ntOptionalType: {
			{terminal(TokenColon), ntType},
			{},
		},
		ntType: {
			{terminal(TokenNumero)},
			{terminal(TokenTexto)},
			{terminal(TokenLogico)},
		},
		ntInitializer: {
			{terminal(TokenAssign), "ValorInicial"},
			{},
		},
		ntAssignment: {{terminal(TokenIdentifier), "Alvo"}},
		ntRead:       {{terminal(TokenLeia), terminal(TokenIdentifier), "Indices"}},
		ntShow:       {{terminal(TokenEscreva), ntExpression, "MaisValores"}},
		ntBlock: {{
			terminal(TokenColon), terminal(TokenNewline), terminal(TokenIndent),
			ntCommand, ntList, terminal(TokenDedent),
		}},
		ntDecision: {{terminal(TokenSe), ntExpression, ntBlock, ntAlternative}},
		ntAlternative: {
			{terminal(TokenSenao), ntAfterElse},
			{},
		},
		ntAfterElse: {
			{terminal(TokenSe), ntExpression, ntBlock, ntAlternative},
			{ntBlock},
		},
		ntFor: {{
			terminal(TokenPara), terminal(TokenIdentifier), terminal(TokenEm), ntExpression,
			terminal(TokenRange), ntExpression, ntBlock,
		}},
		ntWhile:      {{terminal(TokenEnquanto), ntExpression, ntBlock}},
		ntRepeat:     {{terminal(TokenRepita), ntBlock, terminal(TokenEnquanto), ntExpression, terminal(TokenNewline)}},
		ntExpression: {{ntConjunction, ntOrTail}},
		ntOrTail: {
			{terminal(TokenOu), ntConjunction, ntOrTail},
			{},
		},
		ntConjunction: {{ntComparison, ntAndTail}},
		ntAndTail: {
			{terminal(TokenE), ntComparison, ntAndTail},
			{},
		},
		ntComparison: {{ntSum, ntOptionalComparison}},
		ntOptionalComparison: {
			{ntComparator, ntSum},
			{},
		},
		ntComparator: {
			{terminal(TokenGreater)},
			{terminal(TokenLess)},
			{terminal(TokenGreaterEqual)},
			{terminal(TokenLessEqual)},
			{terminal(TokenEqualEqual)},
			{terminal(TokenNotEqual)},
		},
		ntSum: {{ntProduct, ntSumTail}},
		ntSumTail: {
			{terminal(TokenPlus), ntProduct, ntSumTail},
			{terminal(TokenMinus), ntProduct, ntSumTail},
			{},
		},
		ntProduct: {{ntUnary, ntProductTail}},
		ntProductTail: {
			{terminal(TokenStar), ntUnary, ntProductTail},
			{terminal(TokenSlash), ntUnary, ntProductTail},
			{},
		},
		ntUnary: {
			{terminal(TokenNao), ntUnary},
			{terminal(TokenPlus), ntUnary},
			{terminal(TokenMinus), ntUnary},
			{ntPrimary},
		},
		ntPrimary: {
			{terminal(TokenNumber)},
			{terminal(TokenString)},
			{terminal(TokenVerdadeiro)},
			{terminal(TokenFalso)},
			{terminal(TokenIdentifier), "Sufixo"},
			{terminal(TokenLeftParen), ntExpression, terminal(TokenRightParen)},
		},
	}
}

func terminal(tokenType TokenType) grammarSymbol { return grammarSymbol(tokenType) }

func computeNullable(g grammar) symbolSet {
	nullable := make(symbolSet)
	changed := true
	for changed {
		changed = false
		for nonterminal, productions := range g {
			if nullable[nonterminal] {
				continue
			}
			for _, production := range productions {
				allNullable := true
				for _, symbol := range production {
					if _, isNonterminal := g[symbol]; !isNonterminal || !nullable[symbol] {
						allNullable = false
						break
					}
				}
				if allNullable {
					nullable[nonterminal] = true
					changed = true
					break
				}
			}
		}
	}
	return nullable
}

func computeFirst(g grammar, nullable symbolSet) map[grammarSymbol]symbolSet {
	first := make(map[grammarSymbol]symbolSet, len(g))
	for nonterminal := range g {
		first[nonterminal] = make(symbolSet)
	}

	changed := true
	for changed {
		changed = false
		for nonterminal, productions := range g {
			for _, production := range productions {
				selection, _ := firstOfSequence(production, g, nullable, first)
				if addSet(first[nonterminal], selection) {
					changed = true
				}
			}
		}
	}
	return first
}

func computeFollow(
	g grammar,
	nullable symbolSet,
	first map[grammarSymbol]symbolSet,
	start grammarSymbol,
	end grammarSymbol,
) map[grammarSymbol]symbolSet {
	follow := make(map[grammarSymbol]symbolSet, len(g))
	for nonterminal := range g {
		follow[nonterminal] = make(symbolSet)
	}
	follow[start][end] = true

	changed := true
	for changed {
		changed = false
		for left, productions := range g {
			for _, production := range productions {
				for index, symbol := range production {
					if _, isNonterminal := g[symbol]; !isNonterminal {
						continue
					}
					firstSuffix, suffixNullable := firstOfSequence(production[index+1:], g, nullable, first)
					if addSet(follow[symbol], firstSuffix) {
						changed = true
					}
					if suffixNullable && addSet(follow[symbol], follow[left]) {
						changed = true
					}
				}
			}
		}
	}
	return follow
}

func firstOfSequence(
	sequence []grammarSymbol,
	g grammar,
	nullable symbolSet,
	first map[grammarSymbol]symbolSet,
) (symbolSet, bool) {
	result := make(symbolSet)
	for _, symbol := range sequence {
		if _, isNonterminal := g[symbol]; !isNonterminal {
			result[symbol] = true
			return result, false
		}
		addSet(result, first[symbol])
		if !nullable[symbol] {
			return result, false
		}
	}
	return result, true
}

func addSet(destination, source symbolSet) bool {
	changed := false
	for symbol := range source {
		if !destination[symbol] {
			destination[symbol] = true
			changed = true
		}
	}
	return changed
}

func assertTableChoice(
	t *testing.T,
	table map[grammarSymbol]map[grammarSymbol]int,
	nonterminal grammarSymbol,
	lookahead grammarSymbol,
	want int,
) {
	t.Helper()
	got, exists := table[nonterminal][lookahead]
	if !exists || got != want {
		t.Fatalf("M[%s, %s] = %d, %v; want production %d", nonterminal, lookahead, got, exists, want)
	}
}

func assertSetContainsExactly(t *testing.T, name string, got symbolSet, want ...grammarSymbol) {
	t.Helper()
	expected := make(symbolSet, len(want))
	for _, symbol := range want {
		expected[symbol] = true
	}
	assertSymbolSetEqual(t, name, got, expected)
}

func assertSymbolSetEqual(t *testing.T, name string, got, want symbolSet) {
	t.Helper()
	if fmt.Sprint(sortedSymbols(got)) != fmt.Sprint(sortedSymbols(want)) {
		t.Fatalf("%s = {%s}, want {%s}", name, strings.Join(sortedSymbols(got), ", "), strings.Join(sortedSymbols(want), ", "))
	}
}

func sortedSymbols(set symbolSet) []string {
	symbols := make([]string, 0, len(set))
	for symbol := range set {
		symbols = append(symbols, string(symbol))
	}
	slices.Sort(symbols)
	return symbols
}

func sortedGrammarNonterminals(g grammar) []grammarSymbol {
	nonterminals := make([]grammarSymbol, 0, len(g))
	for nonterminal := range g {
		nonterminals = append(nonterminals, nonterminal)
	}
	slices.Sort(nonterminals)
	return nonterminals
}
