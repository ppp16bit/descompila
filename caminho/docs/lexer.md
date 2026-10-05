# Analisador léxico do Caminho

O analisador léxico transforma o código-fonte em uma sequência de `Token` e
diagnósticos léxicos. Ele é a primeira etapa do interpretador:

```text
código-fonte → lexer → tokens → parser
```

O parser recebe os tokens, mas não recebe automaticamente os diagnósticos do
lexer. Portanto, o fluxo que integra as etapas deve verificar os dois conjuntos
de diagnósticos antes de considerar um programa pronto para as etapas seguintes.

## Uso

```go
tokens, diagnostics := language.Lex(source)
```

`Lex` sempre termina a sequência com `EOF`, inclusive para uma entrada vazia.
Uma segunda chamada a `ScanTokens` no mesmo lexer retorna os mesmos tokens e
diagnósticos, sem escanear a entrada novamente.

## Estrutura de um token

Cada token possui:

```go
type Token struct {
    Type      TokenType
    Lexeme    string
    Canonical string
    Line      int
    Column    int
}
```

- `Type` identifica a categoria usada pelas decisões sintáticas do parser.
- `Lexeme` preserva a grafia original consumida no código-fonte.
- `Canonical` contém o nome normalizado em NFC somente para identificadores.
- `Line` e `Column` são posições iniciadas em 1 e apontam para o primeiro
  caractere do token.

`NEWLINE`, `INDENT`, `DEDENT` e `EOF` são tokens estruturais e possuem
`Lexeme` vazio. Eles devem ser descritos pelos seus tipos nos diagnósticos.

Por exemplo:

```caminho
se verdadeiro:
    exiba "Olá"
```

produz, omitindo os campos de posição:

```text
SE VERDADEIRO COLON NEWLINE INDENT EXIBA STRING NEWLINE DEDENT EOF
```

## Tokens reconhecidos

### Palavras reservadas

As palavras reservadas são reconhecidas com diferenciação entre maiúsculas e
minúsculas:

```text
var numero texto logico verdadeiro falso
se senao para em enquanto repita pare
leia exiba e ou nao
```

Por exemplo, `var` produz `VAR`, mas `Var` produz `IDENTIFIER`.

### Identificadores

Um identificador começa com uma letra Unicode ou `_`. Os caracteres seguintes
podem ser letras, dígitos, `_` ou marcas Unicode. Assim, identificadores podem
usar diferentes alfabetos e acentos:

```caminho
ação = 1
acaó = 2
```

O `Lexeme` mantém a forma escrita. Para identificadores, `Canonical` usa a
normalização Unicode NFC, permitindo que grafias Unicode equivalentes sejam
comparadas pelas etapas posteriores.

O lexer não resolve nomes, não verifica redeclarações e não faz análise
semântica.

### Números

Números são sequências de dígitos, com uma parte decimal opcional:

```text
10
3.14
```

O lexema numérico é preservado como foi escrito. O sinal não faz parte do
token: `-10` produz `MINUS NUMBER`, e o parser decide se `-` é unário.

Um ponto pertence ao número somente quando é seguido por um dígito. Dois
pontos formam sempre o intervalo `RANGE`:

```text
1..5  → NUMBER RANGE NUMBER
1.5   → NUMBER
```

O lexer não converte números para `float64` nem verifica tipos ou divisão por
zero.

### Textos

Textos começam e terminam com aspas duplas e não podem atravessar uma linha.
O `Lexeme` inclui as aspas e preserva o conteúdo original:

```caminho
"Olá, $nome"
"Resultado: ${numero1 + numero2}"
```

Para o lexer, `$nome` e `${numero1 + numero2}` permanecem texto: ele não executa
interpolação, não interpreta escapes e não cria tokens para o conteúdo interno
da string. O parser estrutura essas formas posteriormente. Por isso, o lexer
também preserva `#` dentro de `STRING`; o parser permite esse caractere nas
partes literais, mas o rejeita dentro de `${expressao}`.

Se as aspas de fechamento estiverem ausentes, o lexer registra um diagnóstico
na posição da abertura. Textos inválidos não geram um token `STRING` parcial.

### Operadores e delimitadores

| Grafia | Token |
|---|---|
| `+` | `PLUS` |
| `-` | `MINUS` |
| `*` | `STAR` |
| `/` | `SLASH` |
| `>` | `GREATER` |
| `<` | `LESS` |
| `>=` | `GREATER_EQUAL` |
| `<=` | `LESS_EQUAL` |
| `==` | `EQUAL_EQUAL` |
| `!=` | `NOT_EQUAL` |
| `=` | `ASSIGN` |
| `:` | `COLON` |
| `..` | `RANGE` |
| `(` | `LEFT_PAREN` |
| `)` | `RIGHT_PAREN` |

Os operadores de dois caracteres são emitidos como um único token. `!` sozinho
é inválido; `.` sozinho também é inválido, pois intervalos usam `..`.

## Espaços, linhas e comentários

Espaços e tabulações depois do início lógico da linha apenas separam tokens.
Comentários começam em `#` e vão até o fim da linha; seu conteúdo não produz
tokens. Essa regra vale fora de tokens `STRING`; dentro de uma string, `#` faz
parte do texto e sua validade em uma expressão interpolada é verificada pelo
parser.

Linhas vazias e linhas que contêm somente espaços, tabulações ou comentários
não produzem `NEWLINE` e não alteram a indentação aberta.

Uma linha com código produz `NEWLINE` depois do último token, inclusive quando
é a última linha física e não termina com uma quebra. Quebras `LF`, `CRLF` e
`CR` são aceitas.

## Indentação e blocos

O lexer transforma mudanças de indentação em `INDENT` e `DEDENT`, para que o
parser não precise recalcular espaços. A pilha começa com largura zero.

- Uma largura maior que a do bloco atual emite `INDENT`.
- Uma largura igual mantém o bloco atual.
- Uma largura menor emite um ou mais `DEDENT`.
- A largura reduzida deve corresponder a um nível anteriormente aberto.

Tabulações avançam até a próxima parada de oito colunas para calcular a largura
da indentação. Ainda assim, cada tabulação ocupa uma coluna na posição do
token. Por exemplo, uma tabulação depois de três espaços leva a largura lógica
8, não 11.

Quando a largura não corresponde a nenhum nível aberto, o lexer emite os
`DEDENT` possíveis e registra um diagnóstico na linha, coluna 1. Ao chegar ao
fim da entrada, todos os blocos restantes são fechados com `DEDENT` antes de
`EOF`.

## Diagnósticos e recuperação

Os diagnósticos léxicos têm mensagem, linha e coluna. O lexer continua quando é
seguro avançar, permitindo que uma entrada apresente mais de um problema.

São exemplos de erros diagnosticados:

- byte que não forma um caractere UTF-8 válido;
- texto sem aspas de fechamento;
- `!` sem `=`;
- `.` sem outro `.`;
- símbolo não reconhecido;
- indentação que não corresponde a um bloco aberto.

Ao encontrar UTF-8 inválido, o lexer consome pelo menos um byte antes de
continuar, garantindo progresso. O mesmo princípio vale para símbolos
inválidos: o caractere problemático não fica preso em um ciclo de análise.
