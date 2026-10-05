# Análise semântica

A análise semântica é executada sobre a AST produzida pelo parser por meio de
`Analyze(program)`. Ela não executa o programa e não altera `Program.Valid`, que
continua representando somente a ausência de diagnósticos sintáticos.

## Contrato de entrada

No fluxo normal, o código que coordena as etapas deve:

1. chamar `Lex` e preservar seus diagnósticos;
2. chamar `Parse` e preservar seus diagnósticos;
3. chamar `Analyze` somente quando não existirem diagnósticos léxicos nem
   sintáticos, a AST não for nula e `Program.Valid` for verdadeiro;
4. considerar em conjunto os diagnósticos léxicos, sintáticos e semânticos
   antes de encaminhar uma árvore às etapas futuras.

O parser recebe tokens, não os diagnósticos do lexer. Por isso,
`Program.Valid == true` informa apenas que o parser não encontrou erro
sintático; esse valor não comprova validade léxica nem semântica. O coordenador
não deve chamar `Analyze` depois de uma falha anterior apenas para acrescentar
outro diagnóstico de recusa.

Como proteção para chamadas diretas, `Analyze(nil)` retorna um diagnóstico de
que a AST não foi fornecida. Um programa com `Valid == false` retorna um único
diagnóstico de que a análise não foi realizada devido aos erros sintáticos. Em
ambos os casos, a árvore parcial não é percorrida e `Program.Valid` não é
alterado. Esses diagnósticos da etapa usam `1:1` como posição de fallback
exigida pelo formato atual; ela não representa a posição do erro sintático
original, que permanece nos diagnósticos do parser.

Uma AST parcial continua útil para recuperação e ferramentas de edição, mas
não está apta à análise semântica normal. A análise semântica de árvores
parciais fica fora do escopo atual. Para uma AST construída manualmente,
`Valid: true` afirma que sua estrutura respeita as invariantes de uma árvore
produzida com sucesso pelo parser; `Analyze` não valida defensivamente todos os
campos arbitrários.

## Símbolos e tipos

Cada símbolo preserva o nome original, o nome canônico fornecido pelo lexer, o
tipo e seu estado inicial. A resolução utiliza o nome canônico e não normaliza
identificadores novamente. A identidade usada na análise de fluxo é o próprio
símbolo, não apenas seu texto, para que declarações de escopos diferentes não
sejam confundidas.

Os tipos semânticos são `numero`, `texto` e `logico`. Uma declaração com
inicializador pode inferir o tipo; uma declaração sem inicializador precisa
informá-lo. Tipos não mudam após definidos. Declarações inválidas são mantidas
como símbolos parciais apenas para reduzir diagnósticos em cascata.

O campo interno `Symbol.Invalid` distingue uma declaração comprometida de uma
variável válida que apenas ainda não foi inicializada. Ele é marcado tanto para
`var nome` quanto quando o inicializador possui uma referência, operação ou
interpolação semanticamente inválida. Referências posteriores ao símbolo
inválido propagam esse estado sem produzir mensagens secundárias de variável
não inicializada, e atribuições ou leituras posteriores não reparam a
declaração.

O tipo permanece armazenado quando é conhecido independentemente do erro: uma
anotação explícita nunca é perdida, e resultados de tipo fixo, como uma string
interpolada, podem conservar `texto` mesmo quando uma de suas partes é inválida.
Isso permite informar incompatibilidades de tipo independentes. A declaração
continua inválida e não inicializada. Em contraste, uma declaração válida com
tipo e sem valor mantém `Invalid == false`; seu uso antes de uma atribuição ou
leitura válida continua gerando o diagnóstico de variável não inicializada.

A análise de expressões retorna separadamente o tipo conhecido (`TypeName`) e
a validade semântica (`bool`). O tipo vazio representa desconhecimento, não um
tipo da linguagem. Um resultado inválido não apaga um tipo conhecido: por
exemplo, após `var valor: texto = ausente`, tanto `valor + 1` quanto `-valor` e
`se valor:` informam incompatibilidades independentes do erro de `ausente`.
Referências a variáveis tipadas ainda não inicializadas também conservam seu
tipo, sem deixar de informar o erro de inicialização nos caminhos alcançáveis.

Operadores verificam os tipos necessários quando conhecidos, mesmo com
operandos inválidos. Se os tipos forem compatíveis, conservam o tipo do
resultado, mas sua validade continua falsa se algum operando for inválido.
Isso permite propagar tipo e invalidade por declarações dependentes sem
inicializá-las nem repetir o diagnóstico original. Não são produzidas
incompatibilidades especulativas quando falta o tipo de um operando; uma
operação incompatível também não fornece tipo de resultado para novos
diagnósticos derivados. Condições e limites verificam o tipo conhecido
independentemente da validade da expressão. Em particular, uma string com
interpolação inválida continua sendo `texto`, incompatível com uma condição
`logico`, embora suas partes já tenham gerado diagnósticos próprios.

Uma atribuição semanticamente inválida não compromete a declaração válida que
já existia: ela apenas deixa de inicializar o símbolo naquele caminho. Todos os
operandos de uma expressão binária e todas as partes de uma interpolação
continuam sendo analisados, mesmo quando um deles já propagou um estado
inválido, para que erros independentes não sejam ocultados.

Na execução, `numero` usa `float64`. Esta decisão não muda o lexer nem a AST: os
literais numéricos continuam preservando o lexema original, e o interpretador
faz a conversão com tratamento de erros. Conversão e validade do valor em
runtime permanecem fora da responsabilidade da análise semântica.

## Interpolação de textos

O lexer mantém seu contrato: uma string completa continua sendo emitida como
um único token `STRING`, com a grafia original. Ao consumir esse token, o parser
preenche `StringLiteral.Parts` com três formas estruturadas:

- `StringTextPart` para texto literal;
- `StringIdentifierPart` para `$nome`, preservando nome original e identidade
  canônica NFC;
- `StringExpressionPart` para `${expressao}`, preservando a grafia completa e
  a AST da expressão.

O reconhecimento não altera a gramática LL(1) externa: `STRING` continua sendo
uma alternativa de `Primario`. Para `${expressao}`, o conteúdo é tokenizado
com o lexer existente e analisado pelas mesmas funções de expressão do parser.
Isso preserva precedência e associatividade e impede que declarações ou
comandos sejam aceitos. O parser exige que toda a interpolação seja consumida.
Erros na estrutura da interpolação fazem parte dos diagnósticos sintáticos e
deixam `Program.Valid` falso, impedindo a chamada normal de `Analyze`. Nas
interpolações sintaticamente válidas, resolução de nomes, inicialização e tipos
produzem diagnósticos separados de `Analyze`; portanto, o fluxo anterior à
execução deve considerar os diagnósticos léxicos, sintáticos e semânticos.

Os tokens e diagnósticos internos são reposicionados para a linha e a coluna do
código-fonte original. As colunas continuam contando caracteres Unicode
decodificados, como no lexer principal.

Durante a análise semântica, cada referência curta é tratada como uma referência
de identificador e cada expressão interpolada passa pelas mesmas verificações
de nomes, escopos, inicialização e operadores das demais expressões. `numero`,
`texto` e `logico` podem ser interpolados. Independentemente do tipo das partes,
a expressão de string produz `texto`. O executor já converte esses valores com
a mesma formatação usada por `exiba`; essa conversão permanece fora da
responsabilidade semântica.

As regras atualmente suportadas são:

- textos não possuem escapes;
- um `$` somente inicia interpolação quando é seguido por `{` ou pelo início de
  um identificador; nos demais casos ele permanece literal;
- `${}` e uma interpolação sem `}` produzem diagnóstico sintático;
- `#` é texto fora de `${...}`, mas comentários não são permitidos dentro da
  expressão interpolada; o diagnóstico aponta para o próprio `#`;
- interpolações aninhadas são rejeitadas;
- aspas dentro de `${...}` não são suportadas, pois encerram o token `STRING`
  externo.

Assim, `"Número #1"` e `"# ${1 + 2}"` são válidos, enquanto
`"${1 # comentario}"` é rejeitado. O reconhecimento do `#` acontece durante a
busca da chave que encerra a interpolação, antes da tokenização interna, para
que o lexer não descarte o trecho como se fosse um comentário de linha. A
interpolação inválida conserva sua grafia na AST parcial e não impede a análise
das partes independentes seguintes.

Ainda é necessária uma decisão de linguagem antes de introduzir uma forma de
escapar `$` ou aspas e antes de permitir, se desejado, interpolações aninhadas.

## Estado e resultado de fluxo

O estado de inicialização é um mapa independente para cada caminho alcançável,
indexado pela identidade do símbolo. Uma atribuição ou um `leia` válido produz
um novo estado no qual o símbolo está inicializado. Operações inválidas não
inicializam variáveis.

O resultado de analisar uma sequência separa três informações:

- o estado dos caminhos que chegam normalmente ao próximo comando;
- se existe algum caminho que continua normalmente;
- os estados dos caminhos encerrados por `pare`.

Variáveis locais são removidas de todos esses estados ao sair do escopo.

## Decisões

Cada ramo de `se`, `senao se` e `senao` começa com uma cópia independente do
estado de entrada. Na saída, um símbolo fica definitivamente inicializado
somente se estiver inicializado em todos os caminhos que continuam.

Uma decisão sem `senao` inclui também o caminho em que nenhuma condição foi
satisfeita. Condições constantes não são avaliadas nesta etapa; portanto, até
`se verdadeiro` conserva conceitualmente as duas possibilidades quando não há
`senao`.

Um ramo encerrado por `pare` não participa da combinação dos caminhos que
continuam dentro do corpo. Seu estado é encaminhado separadamente ao laço mais
próximo.

## Laços e `pare`

`pare` preserva o estado existente em seu ponto e encerra o caminho atual. O
laço mais próximo consome esses estados; um laço interno não interrompe um laço
externo.

- `enquanto` inclui a saída com zero iterações, as saídas normais do corpo e as
  saídas por `pare`. Por isso, uma inicialização exclusiva do corpo não é
  garantida depois do laço.
- `para` analisa os limites antes de criar seu iterador local, numérico e
  inicializado. Esse símbolo é marcado como contador controlado pelo laço:
  referências são permitidas, mas atribuições e `leia` dirigidos a ele são
  rejeitados, inclusive em blocos internos e em código inalcançável. O avanço
  automático do executor não corresponde a uma atribuição escrita pelo aluno.
  Conservadoramente, o fluxo também inclui uma saída com zero iterações. Não há
  avaliação dos limites para provar que o intervalo executa ao menos uma vez.
- `repita` não possui saída com zero execuções. Sua saída combina o estado do
  término normal da primeira passagem com todos os estados capturados por
  `pare`. Quando há caminhos que terminam o corpo normalmente, a condição final
  é verificada usando somente a combinação desses estados; estados capturados
  por `pare` não são usados como entrada da condição. Quando todos os caminhos
  terminam em `pare`, a condição fica inalcançável, mas ainda é verificada
  quanto a nomes, tipos e operadores, sem cobrar inicialização.

O escopo aberto para o corpo de `repita` permanece ativo durante sua condição
final. Assim, uma declaração local do corpo pode ser resolvida nessa condição,
mas deixa de existir quando a iteração termina ou o laço é encerrado.

O analisador não avalia o valor das condições. Assim, um término normal de
`repita` é considerado capaz de sair pela condição em alguma verificação
futura.

## Código inalcançável

A alcançabilidade é informada separadamente do mapa de inicialização. Assim, o
analisador não precisa fingir que todos os símbolos estão inicializados para
verificar um trecho inalcançável.

Comandos posteriores a um `pare` válido e a condição final inalcançável de
`repita` continuam sendo percorridos para verificar:

- resolução de nomes e escopos;
- tipos e compatibilidade de operadores;
- regras de declarações;
- validade contextual dos comandos;
- referências e operadores dentro de interpolações.

Nesses trechos, apenas o diagnóstico dependente do caminho — uso antes da
inicialização — é omitido. Atribuições, leituras e declarações são analisadas,
mas seus efeitos ficam destacados e não alteram estados alcançáveis. Um `pare`
inalcançável também não cria uma saída efetiva do laço. Se o mesmo símbolo for
usado depois em um caminho alcançável, sua inicialização continua sendo
verificada normalmente.

## Limitações atuais

- não há avaliação de condições constantes;
- o `para` pode rejeitar um programa cuja inicialização depender de provar que
  um intervalo executa pelo menos uma vez;
- não existe sintaxe de escape para representar uma aspa dentro de `${...}` ou
  para forçar `$nome` a permanecer inteiramente literal;
- interpolações aninhadas permanecem inválidas enquanto sua sintaxe e seu
  significado não forem definidos;
- esta etapa não executa programas, não converte entrada nem armazena valores
  de runtime; essas responsabilidades pertencem ao executor.
