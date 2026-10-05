# CLI do Caminho

A CLI executa um arquivo por processo usando diretamente o fluxo
`Lex → Parse → Analyze → Execute` exposto por `language.Run`.

## Uso

No diretório do módulo:

```sh
go run ./cmd/caminho --help
go run ./cmd/caminho examples/v1/entrada_decisao.cam
go run ./cmd/caminho --explicar examples/v1/para_interpolacao.cam
go build -o caminho ./cmd/caminho
```

A extensão `.cam` é recomendada, mas não obrigatória. `--explicar` pode
aparecer antes ou depois do caminho do arquivo. `--help` deve ser usado
sozinho. A CLI aceita exatamente um arquivo e não lê código-fonte de `stdin`,
que fica reservado para os comandos `leia`.

O binário criado por `go build -o caminho` fica na raiz do módulo. Para não
manter artefatos na árvore de trabalho, também é possível usar um destino
temporário ou criar um diretório local de binários:

```sh
mkdir -p bin
go build -o bin/caminho ./cmd/caminho
```

## Entrada, saída e explicações

`exiba` escreve somente em `stdout`, com a quebra de linha produzida pelo
executor. Diagnósticos, erros e explicações usam `stderr`, permitindo que a
saída do programa seja redirecionada separadamente.

No modo normal, o callback de eventos fica desativado. Com `--explicar`, os
eventos são apresentados sincronamente em português conforme ocorrem. A CLI
explica declarações, atribuições, operações, curto-circuito, leituras, decisões,
intervalos, iterações, condições, `pare` e saídas. O diagnóstico terminal
completo é apresentado a partir de `ExecutionResult`, evitando repetir o erro
que também aparece como evento terminal.

Cada `leia` solicita uma linha completa de `stdin`. A CLI remove somente `LF`
ou `CRLF`; espaços, texto vazio e uma última linha sem terminador são
preservados. EOF sem qualquer conteúdo é erro. A conversão para `numero`,
`texto` ou `logico` continua pertencendo ao executor e uma entrada inválida não
é solicitada novamente.

A implementação usa `bufio.Reader`, sem o limite padrão de linha de
`bufio.Scanner`. Uma linha muito grande ainda exige memória proporcional ao seu
tamanho.

## Cancelamento

O processo transforma `Ctrl+C` em cancelamento do `context.Context`. Isso
interrompe programas em execução, inclusive laços infinitos, com código 130.

Uma leitura comum de terminal pode permanecer bloqueada mesmo depois que o
contexto é cancelado. Para permitir a saída durante `leia`, a CLI mantém uma
única goroutine dedicada à entrada, com uma solicitação por vez e canais
limitados. O callback de `Host.Read` deixa de esperar assim que o contexto é
cancelado; a goroutine pode continuar bloqueada no leitor do sistema até o
processo terminar. Leitores recebidos pela lógica testável não são fechados
pela CLI.

## Códigos de saída

| Código | Significado |
| ---: | --- |
| `0` | ajuda apresentada ou execução concluída |
| `1` | erro de arquivo, análise, execução ou host |
| `2` | argumentos inválidos |
| `130` | execução interrompida por `Ctrl+C` |

Saídas já entregues antes de uma falha permanecem em `stdout`. Se o
cancelamento ocorrer junto de uma falha externa independente, o estado final é
130 e a causa externa também é apresentada uma vez.

## Exemplos

- `examples/v1/entrada_decisao.cam`: lê um número e escolhe um ramo;
- `examples/v1/para_interpolacao.cam`: percorre um intervalo e interpola o
  contador;
- `examples/v1/repita_pare.cam`: encerra uma repetição com `pare`.

A CLI não oferece REPL, servidor, API, editor ou interface web.
