# Interpretador tree-walk

O interpretador percorre diretamente a AST validada, sem gerar bytecode e sem
depender de terminal, HTTP, frontend ou banco de dados. Nesta primeira etapa ele
executa expressões, variáveis, interpolação e `exiba`. Entrada, decisões, laços
e `pare` permanecem pendentes e geram diagnóstico explícito se alcançados.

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

`Read` já faz parte do contrato, mas ainda não é chamado. `Write` recebe a saída
de `exiba`, incluindo a quebra de linha. `Emit` é opcional; quando ausente, os
eventos ficam desativados. Um programa que tenta produzir saída sem `Write`
termina com `ErrWriteCallbackMissing`, sem panic.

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
- operação unária ou binária;
- curto-circuito e posição da expressão ignorada;
- saída;
- erro de execução;
- cancelamento.

Os valores são copiados para o evento no instante da emissão. Uma atribuição
posterior não muda o valor anterior registrado. Operações que falham não emitem
um resultado bem-sucedido. O evento de saída ocorre somente depois que `Write`
retorna com sucesso.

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
encontra o `HostError` que identifica `produzir saída` ou `emitir evento`. Uma
falha de `Emit` impede novas tentativas nesse emissor, inclusive a emissão
recursiva de um evento sobre a própria falha.

Os callbacks são síncronos e cooperativos. Depois que um callback retorna, seu
efeito pode já ter sido recebido pelo host e não existe rollback. Isso também
vale para o evento de término: se o próprio callback cancelar o contexto após
recebê-lo, o resultado será cancelado e poderá haver uma tentativa posterior de
entregar `EventCancelled`. Se essa tentativa terminal falhar, a causa é anexada
ao resultado sem uma nova tentativa de emissão.

## Estado desta etapa

Implementado:

- valores e ambientes de execução;
- declarações, atribuições e referências;
- todas as expressões atuais;
- interpolação estruturada;
- `exiba`;
- eventos explicativos;
- erros numéricos, falhas do host e cancelamento;
- coordenação de lexer, parser, análise semântica e execução.

Ainda pendente:

- conversão e execução de `leia`;
- `se`, `senao se` e `senao`;
- `para`, `enquanto` e `repita`;
- transferência de controle de `pare`;
- avanço automático do contador de `para`;
- integração com qualquer interface concreta.
