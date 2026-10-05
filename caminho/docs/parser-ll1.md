# Parser preditivo LL(1)

Este documento registra a gramática sintática usada pelo parser do Caminho e a
validação LL(1) realizada durante a refatoração. O teste
`internal/language/grammar_ll1_test.go` recalcula anulabilidade, FIRST, FOLLOW e
a tabela M. O teste falha se duas produções tentarem ocupar a mesma célula.

## Decisões preservadas e pontos formalizados

Já faziam parte da especificação da linguagem:

- blocos são definidos por indentação e cabeçalhos de bloco terminam com `:`;
- linhas vazias e comentários fora de tokens `STRING` são tratados pelo lexer;
- `senao se` é escrito com as duas palavras reservadas existentes;
- `repita` termina em `enquanto condição`, sem `:` nessa condição;
- `nao` tem precedência maior que multiplicação e divisão;
- o intervalo de `para` é inclusivo, crescente ou decrescente;
- interpolação usa `$nome` e `${expressao}` como sintaxe de linguagem.

Esta refatoração formaliza, sem acrescentar palavras reservadas ou tokens:

- programa vazio é sintaticamente válido;
- um bloco deve conter pelo menos um comando;
- o lexer fornece `NEWLINE`, inclusive para a última linha com código sem quebra
  física, e o parser não recria linhas nem indentação;
- `senao se` é analisado como `SENAO SE`, não como um token novo;
- todos os comparadores têm o mesmo nível e só um comparador é permitido por
  `Comparacao`; por isso, `1 < idade < 18` é rejeitado;
- `nao`, `+` unário e `-` unário ficam acima de `*` e `/`; assim,
  `nao idade >= 18` significa `(nao idade) >= 18`, enquanto a negação da
  comparação inteira exige `nao (idade >= 18)`;
- `exiba (2 + 3)` contém uma expressão agrupada, não uma chamada de função;
- `RANGE` só é aceito entre as duas expressões do cabeçalho de `para`;
- os laços crescente e decrescente têm a mesma estrutura sintática; a direção
  será determinada apenas na execução;
- `pare` é sempre reconhecido sintaticamente; verificar se está em um laço é
  responsabilidade da análise semântica;
- strings preservam conteúdo e grafia, enquanto o parser estrutura `$nome` e
  `${expressao}` sem alterar a alternativa `STRING` da gramática externa;
- `#` permanece literal fora de `${...}`, mas é rejeitado dentro de uma
  expressão interpolada antes que a tokenização interna possa tratá-lo como
  comentário.

## Gramática

`ε` representa a produção vazia.

```text
Programa → Lista EOF

Lista → Comando Lista | ε

Comando → Simples NEWLINE | Decisao | Para | Enquanto | Repita

Simples → Declaracao | Atribuicao | Leitura | Exibicao | PARE

Declaracao → VAR IDENTIFIER TipoOpcional Inicializador
TipoOpcional → COLON Tipo | ε
Tipo → NUMERO | TEXTO | LOGICO
Inicializador → ASSIGN Expr | ε
Atribuicao → IDENTIFIER ASSIGN Expr
Leitura → LEIA IDENTIFIER
Exibicao → EXIBA Expr

Bloco → COLON NEWLINE INDENT Comando Lista DEDENT

Decisao → SE Expr Bloco Alternativa
Alternativa → SENAO DepoisSenao | ε
DepoisSenao → SE Expr Bloco Alternativa | Bloco

Para → PARA IDENTIFIER EM Expr RANGE Expr Bloco
Enquanto → ENQUANTO Expr Bloco
Repita → REPITA Bloco ENQUANTO Expr NEWLINE

Expr → Conjuncao OuResto
OuResto → OU Conjuncao OuResto | ε
Conjuncao → Comparacao EResto
EResto → E Comparacao EResto | ε
Comparacao → Soma ComparacaoOpcional
ComparacaoOpcional → Comparador Soma | ε
Comparador → GREATER | LESS | GREATER_EQUAL | LESS_EQUAL
            | EQUAL_EQUAL | NOT_EQUAL
Soma → Produto SomaResto
SomaResto → PLUS Produto SomaResto | MINUS Produto SomaResto | ε
Produto → Unario ProdutoResto
ProdutoResto → STAR Unario ProdutoResto | SLASH Unario ProdutoResto | ε
Unario → NAO Unario | PLUS Unario | MINUS Unario | Primario
Primario → NUMBER | STRING | VERDADEIRO | FALSO | IDENTIFIER
          | LEFT_PAREN Expr RIGHT_PAREN
```

As continuações de listas e operadores são escritas recursivamente na gramática
para facilitar o cálculo formal. No código, elas são loops. A AST é acumulada à
esquerda nesses loops, preservando `(10 - 3) - 2` e `(20 / 5) / 2`.

## Anulabilidade, FIRST e FOLLOW

Abreviações usadas nas tabelas:

```text
C = {VAR, IDENTIFIER, LEIA, EXIBA, PARE, SE, PARA, ENQUANTO, REPITA}
S = {VAR, IDENTIFIER, LEIA, EXIBA, PARE}
P = {NUMBER, STRING, VERDADEIRO, FALSO, IDENTIFIER, LEFT_PAREN}
X = P ∪ {NAO, PLUS, MINUS}
K = {GREATER, LESS, GREATER_EQUAL, LESS_EQUAL, EQUAL_EQUAL, NOT_EQUAL}
D = C ∪ {DEDENT, EOF}
H = {COLON, NEWLINE, RANGE, RIGHT_PAREN}
J = H ∪ {OU}
L = J ∪ {E}
M = L ∪ K
N = M ∪ {PLUS, MINUS}
O = N ∪ {STAR, SLASH}
```

Os não-terminais anuláveis são exatamente:

```text
Lista, TipoOpcional, Inicializador, Alternativa, OuResto, EResto,
ComparacaoOpcional, SomaResto, ProdutoResto
```

| Não-terminal | FIRST | FOLLOW |
|---|---|---|
| Programa | `C ∪ {EOF}` | `{EOF}` |
| Lista | `C`, anulável | `{DEDENT, EOF}` |
| Comando | `C` | `D` |
| Simples | `S` | `{NEWLINE}` |
| Declaracao | `{VAR}` | `{NEWLINE}` |
| TipoOpcional | `{COLON}`, anulável | `{ASSIGN, NEWLINE}` |
| Tipo | `{NUMERO, TEXTO, LOGICO}` | `{ASSIGN, NEWLINE}` |
| Inicializador | `{ASSIGN}`, anulável | `{NEWLINE}` |
| Atribuicao | `{IDENTIFIER}` | `{NEWLINE}` |
| Leitura | `{LEIA}` | `{NEWLINE}` |
| Exibicao | `{EXIBA}` | `{NEWLINE}` |
| Bloco | `{COLON}` | `D ∪ {SENAO}` |
| Decisao | `{SE}` | `D` |
| Alternativa | `{SENAO}`, anulável | `D` |
| DepoisSenao | `{SE, COLON}` | `D` |
| Para | `{PARA}` | `D` |
| Enquanto | `{ENQUANTO}` | `D` |
| Repita | `{REPITA}` | `D` |
| Expr | `X` | `H` |
| OuResto | `{OU}`, anulável | `H` |
| Conjuncao | `X` | `J` |
| EResto | `{E}`, anulável | `J` |
| Comparacao | `X` | `L` |
| ComparacaoOpcional | `K`, anulável | `L` |
| Comparador | `K` | `X` |
| Soma | `X` | `M` |
| SomaResto | `{PLUS, MINUS}`, anulável | `M` |
| Produto | `X` | `N` |
| ProdutoResto | `{STAR, SLASH}`, anulável | `N` |
| Unario | `X` | `O` |
| Primario | `P` | `O` |

## Tabela preditiva M

A tabela abaixo agrupa os lookaheads que selecionam a mesma produção. Células
não listadas são erro sintático. O número entre colchetes é o índice da
alternativa, começando em 1 na ordem da gramática acima.

| Não-terminal | Lookahead agrupado → produção |
|---|---|
| Programa | `C ∪ {EOF}` → [1] |
| Lista | `C` → [1]; `{DEDENT, EOF}` → [2] `ε` |
| Comando | `S` → [1]; `SE` → [2]; `PARA` → [3]; `ENQUANTO` → [4]; `REPITA` → [5] |
| Simples | `VAR` → [1]; `IDENTIFIER` → [2]; `LEIA` → [3]; `EXIBA` → [4]; `PARE` → [5] |
| Declaracao | `VAR` → [1] |
| TipoOpcional | `COLON` → [1]; `{ASSIGN, NEWLINE}` → [2] `ε` |
| Tipo | `NUMERO` → [1]; `TEXTO` → [2]; `LOGICO` → [3] |
| Inicializador | `ASSIGN` → [1]; `NEWLINE` → [2] `ε` |
| Atribuicao | `IDENTIFIER` → [1] |
| Leitura | `LEIA` → [1] |
| Exibicao | `EXIBA` → [1] |
| Bloco | `COLON` → [1] |
| Decisao | `SE` → [1] |
| Alternativa | `SENAO` → [1]; `D` → [2] `ε` |
| DepoisSenao | `SE` → [1]; `COLON` → [2] |
| Para | `PARA` → [1] |
| Enquanto | `ENQUANTO` → [1] |
| Repita | `REPITA` → [1] |
| Expr | `X` → [1] |
| OuResto | `OU` → [1]; `H` → [2] `ε` |
| Conjuncao | `X` → [1] |
| EResto | `E` → [1]; `J` → [2] `ε` |
| Comparacao | `X` → [1] |
| ComparacaoOpcional | `K` → [1]; `L` → [2] `ε` |
| Comparador | cada token de `K` seleciona sua alternativa correspondente [1–6] |
| Soma | `X` → [1] |
| SomaResto | `PLUS` → [1]; `MINUS` → [2]; `M` → [3] `ε` |
| Produto | `X` → [1] |
| ProdutoResto | `STAR` → [1]; `SLASH` → [2]; `N` → [3] `ε` |
| Unario | `NAO` → [1]; `PLUS` → [2]; `MINUS` → [3]; `P` → [4] |
| Primario | `NUMBER` → [1]; `STRING` → [2]; `VERDADEIRO` → [3]; `FALSO` → [4]; `IDENTIFIER` → [5]; `LEFT_PAREN` → [6] |

Não há célula com duas produções. Em particular, FIRST da alternativa não vazia
e FOLLOW do respectivo não-terminal são disjuntos em todas as produções `ε`.

## Validação das continuações e recuperação

A tabela M descreve a gramática reconhecida. O parser escrito à mão delega
determinadas verificações de encerramento aos chamadores, em vez de consultar
FOLLOW em cada função. Retornar de uma função de expressão não significa que
o token seguinte foi aceito como encerramento válido.

Por exemplo, `parseSum` retorna quando o próximo token não é `PLUS` nem `MINUS`.
Os níveis externos podem consumir comparadores, `E` e `OU`; depois disso, o
chamador exige o delimitador do contexto. Assim, `exiba 1 + 2 3` é rejeitado por
`finishSimpleCommand`, embora os níveis de expressão tenham retornado uma AST.
Não se acrescentam diagnósticos de FOLLOW em cada nível pelo mesmo token.

| Construção | Responsável pela validação delegada |
|---|---|
| Continuações de operadores | Níveis externos consomem seus operadores; o chamador de `parseExpression` verifica o delimitador final |
| Expressão de comando simples ou condição final de `repita` | `finishSimpleCommand` exige `NEWLINE` |
| Expressão agrupada | `parsePrimary` exige `RIGHT_PAREN` |
| Condição de `se`/`senao se`/`enquanto` e fim do intervalo de `para` | `parseBlock` exige `COLON NEWLINE INDENT` |
| Início do intervalo de `para` | `parseFor` exige `RANGE` |
| Tipo e inicializador opcionais | `parseVariableDeclaration` consome `COLON Tipo` e/ou `ASSIGN Expr`; `finishSimpleCommand` exige `NEWLINE` ao final |
| Ausência de `senao` | A lista envolvente verifica o início do próximo comando ou retorna ao dono de `DEDENT`/`EOF`; no corpo de `repita`, seu chamador exige `ENQUANTO` após o bloco |

`Lista` verifica diretamente os inícios de comando e seu limite estrutural;
`parseBlock` exige o primeiro comando e o fechamento. Um `EOF` que interrompa
um bloco provoca diagnóstico de fechamento ausente. Tokens inesperados não
viram produções vazias aceitas silenciosamente. Os testes de continuação cobrem
erros em cada nível de expressão, declarações, agrupamentos, cabeçalhos e
alternativas, além dos testes existentes de LL(1), precedência e associatividade.

Quando falta um operando, todos os níveis de expressão propagam `nil` antes de
consumir outro operador ou construir um nó. O operando esquerdo já lido não é
usado como substituto de uma operação incompleta. `parseExpression` sincroniza
o restante até um delimitador, sem consumir `NEWLINE`, `DEDENT`, `EOF`, `COLON`,
`RANGE` ou o `RIGHT_PAREN` do chamador. Parênteses abertos durante o descarte são
balanceados localmente, mas uma fronteira de linha ou bloco sempre interrompe
a recuperação. O agrupamento consome seu próprio `RIGHT_PAREN`, se presente.
O fechamento de um comando que já informou erro descarta o restante da linha
sem repetir o diagnóstico; só o responsável pela linha consome `NEWLINE`.

Comparações encadeadas recebem uma orientação para escrever duas comparações
completas ligadas por `e`: `1 < idade e idade < 18`. A gramática continua
permitindo `(1 < idade) < 18`, mas isso não é sugerido como correção: a
incompatibilidade entre os tipos será verificada na análise semântica.

## Contrato e limites da etapa

O parser recebe `[]Token` e decide por `Token.Type`. Identificadores já
tokenizados usam `Token.Canonical` como identidade, sem nova normalização, e
preservam `Token.Lexeme` para apresentação. As referências curtas `$nome` ainda
são texto dentro do token `STRING`: o reconhecimento interno da string extrai
seus nomes e os normaliza em NFC, reutilizando as regras e a função de
normalização do lexer. Em `${expressao}`, os identificadores vêm da tokenização
interna e também usam `Token.Canonical`.

O parser não recalcula indentação e descreve tokens estruturais pelo tipo, pois
`NEWLINE`, `INDENT`, `DEDENT` e `EOF` têm lexema vazio.

Quem fornece tokens diretamente a `Parse`, sem usar o fluxo normal `Lex` seguido
de `Parse`, deve garantir que os lexemas completos já foram validados pelo lexer
e preservar seus diagnósticos. Em particular, o lexer principal é o responsável
por bytes UTF-8 inválidos dentro de um token `STRING`. A tokenização interna de
`${expressao}` não repete esse diagnóstico, mas continua informando erros
léxicos exclusivos da expressão. O fluxo integrado deve reunir os diagnósticos
das duas etapas.

A AST representa sintaxe, não significado. Resolução de nomes, tipos,
inicialização, validade de `pare`, avaliação de condições, direção do intervalo,
entrada, saída e execução continuam fora do parser.

`Program.Valid` indica somente ausência de diagnósticos sintáticos do parser.
Um valor `true` não garante ausência de erros léxicos ou semânticos: o parser
recebe tokens, não os diagnósticos do lexer, e ainda não faz análise semântica.
Por exemplo, o lexer pode informar um símbolo inválido e emitir tokens que o
parser reconhece normalmente. O coordenador das etapas deve preservar os
diagnósticos de `Lex` e `Parse` e somente chamar `Analyze` quando ambos estiverem
vazios, a AST existir e `Program.Valid` for verdadeiro. Ele não deve chamar a
análise semântica após uma falha anterior apenas para produzir um diagnóstico
adicional de recusa.

Quando há diagnósticos sintáticos, o parser marca `Program.Valid` como falso e
pode reter uma AST parcial para recuperação. `Block` é não vazio em programas
sintaticamente válidos, mas pode estar vazio nessa árvore parcial. Campos de
expressão também podem ser `nil` após uma falha; operações binárias construídas
pelo parser sempre possuem ambos os operandos. A árvore parcial não é uma
entrada válida para a análise semântica normal; `Analyze` a recusa sem
percorrê-la. Uma ferramenta que deseje analisar árvores parciais precisará de
um contrato próprio, ainda não implementado.
