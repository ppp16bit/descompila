# Interpretador tree-walk

O interpretador percorre diretamente a AST validada, sem gerar bytecode e sem
depender de terminal, HTTP, frontend ou banco de dados. Nesta etapa ele executa
expressões, variáveis, entrada com `leia`, interpolação, `exiba`, decisões,
`para`, `enquanto`, `repita` e `pare`.

## APIs e fluxo das etapas

O fluxo recomendado para código-fonte é:

```go
result := language.Run(ctx, source, host)
```

`Run` executa, nessa ordem:

1. `Lex`, preservando diagnósticos léxicos;
2. `Parse`, preservando diagnósticos sintáticos e a AST;
3. `Analyze`, somente se as etapas anteriores forem aprovadas;
4. `Execute`, somente quando não houver diagnóstico léxico, sintático ou
   semântico.

Um programa rejeitado antes da execução não chama `Write`, `Read` nem `Emit`.
`ExecutionResult` mantém separadamente os diagnósticos de cada etapa, a AST, a
indicação de início, o cancelamento e erros externos.

Também existe a entrada direta:

```go
result := language.Execute(ctx, program, host)
```

Sua pré-condição é uma AST que já passou pelo fluxo léxico, sintático e
semântico sem diagnósticos. `Program.Valid` informa apenas validade sintática e
não substitui essa pré-condição. `Execute` rejeita AST nula ou sintaticamente
inválida, mas não tenta reconstruir diagnósticos anteriores nem usa
`Program.Valid` como prova de validade semântica.

Cada chamada cria um ambiente raiz novo e não modifica a AST. Por isso, duas
execuções da mesma árvore não compartilham variáveis.

## Host

A integração externa usa callbacks síncronos:

```go
type Host struct {
    Read  func(context.Context, InputRequest) (string, error)
    Write func(context.Context, string) error
    Emit  func(context.Context, Event) error
}
```

Cada comando `leia` que passa pela validação e pelo evento de solicitação chama
`Read` uma vez. `InputRequest` informa o nome original e canônico da variável, o
tipo esperado e a posição do identificador na fonte. O retorno é uma entrada
completa, sem o terminador de linha usado pelo transporte; um futuro adaptador
de terminal será responsável por removê-lo. O interpretador não escreve prompts
em `Write`: o host decide como apresentar a solicitação ao usuário.

`Write` recebe a saída de `exiba`, incluindo a quebra de linha. `Emit` é
opcional; quando ausente, os eventos ficam desativados. Um programa que precisa
de entrada sem `Read` termina com `ErrReadCallbackMissing`; um programa que
precisa produzir saída sem `Write` termina com `ErrWriteCallbackMissing`. Esses
casos não causam panic.

Erros dos callbacks interrompem a execução e permanecem acessíveis por
`errors.Is`/`errors.As` através de `HostError`. Se `Emit` falhar, o interpretador
não tenta usar repetidamente o mesmo canal para explicar sua própria falha.
O contexto é verificado imediatamente antes e depois de cada callback. Assim,
um callback que cancela o contexto e retorna `nil` ainda encerra a execução como
cancelada. Efeitos já aceitos pelo callback, como uma saída entregue por
`Write`, não são desfeitos.

## Valores e ambientes

`Value` mantém tipo explícito e um dos três conteúdos:

- `numero`: `float64`;
- `texto`: `string`;
- `logico`: `bool`.

Não existem conversões implícitas. Literais numéricos continuam preservados na
AST e são convertidos com `strconv.ParseFloat` durante a execução. Erros de
conversão, infinito e `NaN` não viram valores da linguagem. Operações que
produzam um resultado não finito também falham.

`RuntimeVariable` armazena tipo, grafia original, nome canônico, valor e estado
de inicialização, separadamente de `Symbol`, que pertence à análise estática.
Uma declaração tipada sem inicializador não recebe zero, texto vazio ou falso.
O `Environment` pode apontar para um ambiente externo e resolve ou atualiza a
declaração encontrada usando a identidade canônica.

## Decisões e escopos de blocos

Uma decisão avalia primeiro a condição de `se`. Se ela for falsa, as condições
de `senao se` são avaliadas na ordem escrita, até encontrar a primeira
verdadeira. Somente o bloco desse ramo é executado. Se nenhuma condição for
verdadeira, o bloco de `senao` é executado quando existe; sem `senao`, a
execução segue no comando posterior. Condições e blocos ignorados não são
avaliados durante a execução e não produzem leituras, saídas, erros ou eventos
de expressão.

Cada bloco escolhido cria um ambiente local ligado ao ambiente corrente.
Declarações locais deixam de existir ao sair do bloco, enquanto atribuições e
`leia` atualizam a variável resolvida em um ambiente externo. O ambiente
anterior é restaurado inclusive quando o bloco termina por erro ou
cancelamento. Esse mecanismo permite decisões aninhadas e também é usado nas
iterações de laços.

A análise semântica continua verificando todos os ramos antes da execução. Em
runtime, cada condição precisa produzir `logico`, sem conversões implícitas.

## `para`, `enquanto`, `repita`, `pare` e escopos de iteração

`para` avalia o limite inicial e depois o limite final uma única vez, no
ambiente externo e antes de criar seu iterador. Os limites precisam ser valores
`numero` finitos e inteiros, já sujeitos à representação `float64` usada pela
linguagem. O intervalo é inclusivo: usa passo `+1` quando o início é menor ou
igual ao fim e `-1` quando o início é maior. Limites iguais produzem exatamente
uma iteração. Alterações posteriores nas variáveis usadas nos limites não mudam
o intervalo capturado.

O iterador fica inicializado e protegido em um ambiente próprio do laço. O
executor o atualiza por um caminho interno; atribuições e `leia` escritos pelo
aluno continuam proibidos. Cada execução do corpo recebe um ambiente filho novo
e seus locais são descartados ao final da iteração. O iterador também deixa de
existir ao sair do laço, enquanto alterações já concluídas em variáveis externas
permanecem.

Antes de avançar, o executor encerra imediatamente se o contador já alcançou o
limite final. Caso precise avançar, exige que a soma continue finita, produza
progresso e tenha diferença exatamente igual ao passo. Se a precisão de
`float64` não representar esse avanço de uma unidade, a execução termina com
diagnóstico; não há salto silencioso nem repetição causada por arredondamento.

`enquanto` avalia sua condição antes de cada iteração. Uma condição falsa não
inicia o corpo; uma condição verdadeira inicia exatamente uma iteração e volta
a ser avaliada com os valores atuais das variáveis depois do corpo. A execução
usa um laço do executor, sem chamadas recursivas e sem limite automático de
iterações.

Cada execução do corpo recebe um ambiente local novo ligado ao ambiente
externo. Declarações locais são descartadas no fim da iteração; atribuições e
`leia` que resolvem uma variável externa permanecem. O ambiente corrente é
restaurado ao terminar normalmente, por `pare`, erro ou cancelamento.

`repita` inicia o corpo antes de verificar sua condição final. Uma condição
verdadeira inicia outra iteração; uma condição falsa encerra o laço. Por isso,
o corpo executa pelo menos uma vez quando não há erro ou cancelamento anterior.
Cada iteração também recebe um ambiente local novo.

O contrato semântico mantém o escopo do corpo de `repita` aberto durante a
condição final. O executor faz o mesmo: uma declaração local do corpo pode ser
resolvida na condição daquela iteração. Esse ambiente é descartado antes da
próxima iteração e os nomes locais não ficam visíveis depois do laço.

O resultado interno da execução de comandos separa continuação normal, sinal
de `pare` e falha. O sinal não usa `panic`: ele interrompe os comandos restantes,
atravessa blocos e decisões e é consumido pelo laço mais próximo. Assim, um
`pare` de um laço interno não encerra o laço externo. A análise semântica
continua impedindo `pare` fora de laços; se uma AST que viola essa precondição
for executada diretamente, o executor produz um diagnóstico em vez de considerar
a execução bem-sucedida.

## Entrada e conversão

`leia` usa o tipo fixo da variável; o conteúdo recebido nunca infere ou altera
seu tipo. Uma leitura também pode substituir uma variável já inicializada. O
ambiente só é atualizado depois que `Read` retorna sem erro, o contexto continua
ativo e a conversão termina com sucesso.

Para `numero`, espaços nas extremidades são removidos e a grafia precisa conter
um sinal opcional, dígitos ASCII e, opcionalmente, ponto seguido por mais
dígitos. São válidos `12`, `-12`, `+12`, `12.5` e `-0.5`. São rejeitados entrada
vazia, vírgula decimal, espaços internos, notação científica, hexadecimal,
underscores, `NaN`, infinitos e números sem dígitos em um dos lados do ponto. A
grafia é validada antes de `strconv.ParseFloat`; erros de conversão, overflow e
resultados não finitos também são rejeitados.

Para `texto`, o conteúdo é preservado exatamente, inclusive espaços e texto
vazio. Aspas, escapes, `$nome` e `${expressao}` não recebem interpretação
especial. Para `logico`, espaços nas extremidades são removidos e somente
`verdadeiro` e `falso`, em minúsculas, são aceitos.

Entrada inválida produz um diagnóstico na posição do identificador, encerra a
execução e não repete `Read`. Falhas de leitura ou conversão preservam o valor e
o estado de inicialização anteriores.

## Expressões

O executor implementa:

- literais numéricos, textuais e lógicos;
- referências a identificadores;
- agrupamentos;
- `+`, `-` unário e `nao`;
- `+`, `-`, `*` e `/` numéricos;
- comparações numéricas;
- igualdade e diferença entre valores do mesmo tipo;
- `e` e `ou` com curto-circuito.

Operandos são avaliados da esquerda para a direita. Divisão por zero falha
antes de criar um resultado. Igualdade numérica compara exatamente os valores
`float64` com `==`; não existe tolerância aproximada implícita. Assim, efeitos
usuais da representação binária, como `0.1 + 0.2 != 0.3`, permanecem visíveis.

## Interpolação e formatação

O interpretador percorre `StringLiteral.Parts`; ele não analisa novamente
`Raw` ou `Value`. Partes literais são copiadas, `$nome` resolve a variável e
`${expressao}` avalia a AST já construída pelo parser. As partes são avaliadas
da esquerda para a direita.

`FormatValue` é compartilhado por interpolação e `exiba`:

- números inteiros são apresentados como `10`, sem `.0` obrigatório;
- decimais usam ponto e a forma decimal necessária para representar o
  `float64`, sem notação científica;
- lógicos usam `verdadeiro` e `falso`;
- textos não recebem aspas adicionais.

As regras existentes de escapes, comentários e interpolação aninhada não são
alteradas pelo executor.

## Eventos

Eventos são entregues sincronamente e na ordem da execução. O executor não
mantém um histórico próprio; o host decide se deseja armazená-los. Cada evento
possui categoria, posição e dados estruturados. As categorias atuais cobrem:

- início e término bem-sucedido;
- declaração;
- atribuição;
- solicitação e conclusão de `leia`;
- resultado de cada condição de decisão efetivamente avaliada;
- ramo escolhido ou ausência de ramo escolhido;
- intervalo avaliado, condição, início de iteração, `pare` e saída de laços;
- operação unária ou binária;
- curto-circuito e posição da expressão ignorada;
- saída;
- erro de execução;
- cancelamento.

Os valores são copiados para o evento no instante da emissão. Uma atribuição
posterior não muda o valor anterior registrado. Operações que falham não emitem
um resultado bem-sucedido. O evento de saída ocorre somente depois que `Write`
retorna com sucesso.

O evento `read_requested` contém variável e tipo e ocorre antes de `Host.Read`.
Se sua emissão falhar ou cancelar o contexto, o host não é consultado. Depois
da conversão e da atualização do ambiente, `read_completed` registra a entrada
original, o valor convertido e um snapshot do estado anterior. Falha na emissão
desse segundo evento não desfaz a atualização já concluída.

O evento `decision_condition` é emitido depois dos eventos produzidos pela
expressão da condição e registra o resultado lógico, o tipo do ramo e a posição
da decisão. Para `senao se`, `ElseIfIndex` usa índices iniciados em 1. Quando um
ramo é escolhido, `decision_branch` é emitido antes de seu bloco. O mesmo evento
usa o ramo `nenhum` quando todas as condições são falsas e não existe `senao`.
A seleção de `senao` não inventa uma condição avaliada. Condições e blocos
ignorados não emitem eventos.

A posição de `decision_branch` identifica a palavra-chave que selecionou o
ramo: `se` aponta para `se`, `senao se` aponta para o `senao` que inicia a
alternativa e `senao` aponta para sua própria palavra-chave. Quando nenhum ramo
é escolhido, `DecisionBranchNone` usa a posição do `se` inicial. A posição do
bloco permanece independente dessas posições.

Para `para`, os eventos das expressões dos limites ocorrem primeiro, da
esquerda para a direita. Em seguida, `for_range` registra os dois valores, as
posições das expressões, a direção, o passo e a identidade do iterador.
`loop_iteration` aponta para a palavra-chave `para`, usa contagem iniciada em 1
e inclui um snapshot do nome e do valor atual do iterador. O término inclusivo
emite `loop_exit` com motivo `intervalo_concluido`; `para` não inventa um evento
`loop_condition`, pois não existe uma condição escrita pelo aluno.

Para `enquanto`, a sequência de cada ciclo é:

1. eventos da expressão da condição;
2. `loop_condition`, com resultado e número da avaliação;
3. quando verdadeira, `loop_iteration`, com o número da iteração iniciado em
   1, seguido pelos eventos do corpo;
4. quando falsa, `loop_exit` com motivo `condicao_falsa`.

A última condição falsa aumenta `ConditionEvaluation`, mas não inicia uma nova
iteração. `loop_condition` aponta para a expressão da condição;
`loop_iteration` e `loop_exit` apontam para a palavra-chave `enquanto`.

Ao executar `pare`, o evento `loop_break` é emitido uma única vez na posição
da palavra-chave `pare`. Seus dados identificam o tipo, a posição e a iteração
do laço mais próximo. Depois que o sinal chega a esse laço, `loop_exit` é
emitido com motivo `pare`. Erro e cancelamento não são apresentados como saída
normal e, portanto, não emitem `loop_exit` bem-sucedido.

Para `repita`, `loop_iteration` ocorre primeiro, seguido pelos eventos do corpo
e pelos eventos da expressão da condição final. `loop_condition` é emitido
depois dessa avaliação. Se o resultado for verdadeiro, a próxima iteração
começa; se for falso, `loop_exit` usa o motivo `condicao_falsa`. Um `pare` no
corpo produz `loop_break` e `loop_exit` com motivo `pare`, sem avaliar nem emitir
`loop_condition` naquele caminho.

Em `repita`, `loop_iteration` e `loop_exit` apontam para a palavra-chave
`repita`; `loop_condition` aponta para o início da expressão depois do
`enquanto` final, cuja posição é preservada pela AST. Não se deriva a posição
da palavra-chave final por deslocamentos de linha ou coluna. Os contadores de
iterações e avaliações permanecem separados.

Os contadores de avaliações e iterações reiniciam em cada nova execução de um
comando de laço. A posição identifica esse comando na fonte; ela não representa
uma passagem exclusiva nem funciona como identificador global da execução.

## Erros e cancelamento

Erros da linguagem usam `RuntimeDiagnostics`, com `Diagnostic` e posição no
código. Erros externos ficam em `ExecutionResult.Err`, preservando sua causa e
sem criar um diagnóstico de origem fictícia. A execução para no primeiro erro,
mas saídas já aceitas pelo host permanecem entregues.

O contexto é consultado antes de comandos, avaliações e interações. Um
cancelamento produz `Cancelled == true` e mantém `context.Canceled` ou
`context.DeadlineExceeded` em `Err`. Cancelamento é, portanto, distinto de um
diagnóstico do programa. Quando o canal de eventos ainda pode ser usado, há uma
tentativa única de emitir o evento de cancelamento.

Se um callback cancela o contexto e também retorna um erro independente,
`ExecutionResult.Err` combina as duas causas com `errors.Join`. Dessa forma,
`errors.Is` encontra tanto o cancelamento quanto o erro original, e `errors.As`
encontra o `HostError` que identifica `obter entrada com Read`, `produzir saída`
ou `emitir evento`. Uma falha de `Emit` impede novas tentativas nesse emissor,
inclusive a emissão recursiva de um evento sobre a própria falha.

Os callbacks são síncronos e cooperativos. Depois que um callback retorna, seu
efeito pode já ter sido recebido pelo host e não existe rollback. Isso também
vale para o evento de término: se o próprio callback cancelar o contexto após
recebê-lo, o resultado será cancelado e poderá haver uma tentativa posterior de
entregar `EventCancelled`. Se essa tentativa terminal falhar, a causa é anexada
ao resultado sem uma nova tentativa de emissão.

Laços não possuem limite fixo de iterações. O contexto é verificado em cada
ciclo, antes da condição e antes do corpo, além dos pontos de avaliação e de
callback já descritos. Assim, um laço infinito pode ser interrompido mesmo sem
`Emit`, desde que o contexto seja cancelado pelo ambiente e os callbacks
cooperem com ele.

## Estado desta etapa

Implementado:

- valores e ambientes de execução;
- declarações, atribuições e referências;
- entrada com `leia` e conversão pelos tipos primitivos;
- `se`, cadeias de `senao se` e `senao`, com escopos locais;
- `para`, com intervalo inclusivo, iterador protegido e avanço exato;
- `enquanto`, com ambiente local novo por iteração;
- `repita`, com corpo anterior à condição e escopo local visível nela;
- `pare`, propagado por blocos e consumido pelo laço mais próximo;
- todas as expressões atuais;
- interpolação estruturada;
- `exiba`;
- eventos explicativos;
- erros numéricos, falhas do host e cancelamento;
- coordenação de lexer, parser, análise semântica e execução.

Ainda pendente:

- revisão integrada da execução de todos os comandos;
- integração com qualquer interface concreta.
