# Salas colaborativas temporárias

As salas agora funcionam em `cmd/api`. A página simples é
`/collab-proof.html`, servida pelo Vite. A execução individual continua em `/`.
Entradas previamente fornecidas e execução compartilhada estão integradas. As
salas, entradas, snapshots e resultados são temporários, sem persistência.

## Organização e versões

- `internal/rooms`: registro em memória, participantes, credenciais, expiração,
  documento ygo, ownership de awareness e filas limitadas.
- `internal/httpapi/rooms.go`: JSON, validação e admissão WebSocket.
- `internal/rooms/execution.go`: revisões de entradas, captura atômica e ciclo
  de vida da execução. Reutiliza `internal/execution` e a fachada `caminho.Run`.
- `internal/httpapi/room_execution.go`: rotas de entradas e execução, usando a
  mesma projeção de resultados e eventos da execução individual.
- `internal/httpapi/collaboration_socket.go`: transporte WebSocket compartilhado.
- `cmd/api`: inicialização e encerramento coordenado com os handlers e o banco.
- `internal/collabproof` e `cmd/collab-proof`: harness antigo, que agora usa o
  mesmo Document e o mesmo transporte; não é necessário para usar salas.

Mantidas as versões da prova: reearth/ygo v1.54.0, Yjs 13.6.30,
y-websocket 2.1.0, y-codemirror.next 0.3.5, CodeMirror 6.0.2,
@codemirror/state 6.7.6 e @codemirror/view 6.43.15. Go permanece 1.24.4.
Nenhum algoritmo CRDT/OT foi implementado no aplicativo. O transporte usa os
codecs sync, `crdt.ApplyUpdateV1` e awareness do ygo, com framing
compatível com y-websocket (updates V1, sync e awareness, sem Hocuspocus).

## Contrato HTTP

### Criar: POST /api/rooms

Não recebe corpo. Retorna 201, Location e:

```json
{"roomId":"<128 bits aleatórios>","accessCode":"<12 dígitos hexadecimais>","instanceId":"<128 bits aleatórios>"}
```

A sala começa com documento vazio. Identificadores são gerados com crypto/rand;
colisões de salas/códigos ativos são repetidas até um limite de tentativas.
O código é um meio de localizar/compartilhar a sala, sem papéis ou contas.

### Entrar: POST /api/rooms/join

```json
{"accessCode":"ABC123DEF456","name":"Ana"}
```

`name` recebe trim externo, exige 1 a 100 caracteres Unicode; nomes iguais são
permitidos. O código aceita letras sem distinção de caixa e trim externo.
application/json, UTF-8 válido, campos conhecidos e um objeto JSON são
obrigatórios. Corpo máximo: 4.096 bytes. Campos null ou de tipo errado são
rejeitados. Retorna 200:

```json
{"roomId":"...","instanceId":"...","participantId":"...","resumeToken":"...","name":"Ana","color":"#0672c8"}
```

O token possui 256 bits aleatórios; somente seu hash é retido no gerenciador.
Não aparece em listas, URLs, eventos ou logs da aplicação. Os proxies devem
igualmente evitar registrar os cabeçalhos de credenciais.

### Consultar: GET /api/rooms/{roomId}

Exige `Authorization: Bearer <resumeToken>`. Retorna identidade/código da sala,
`source` materializado diretamente no Go e `participants`, sempre array:

```json
{"roomId":"...","accessCode":"...","instanceId":"...","source":"exiba 1","participants":[{"participantId":"...","name":"Ana","color":"#0672c8","connected":true,"connectionId":"..."}]}
```

A página consulta esse estado a cada segundo, sem sobrepor requisições.
Participantes desconectados permanecem visíveis durante o prazo de retomada.
As credenciais nunca fazem parte dessa representação.

### Sair: POST /api/rooms/{roomId}/leave

Exige o mesmo Bearer. Retorna 204, invalida a participação imediatamente e fecha
sua conexão. Não encerra a sala nem desconecta outros participantes. Não existe
encerramento manual da sala nesta etapa.

Erros JSON usam `code` e `message`: 400 para validação, 401
`invalid_participation`, 404 `room_not_found` (inexistente ou expirada), 413
para corpo excessivo, 415 para mídia incorreta, 429 `room_limit_exceeded`,
503 `rooms_unavailable` durante encerramento, 500 sem detalhes internos.
Métodos incompatíveis retornam 405 e Allow.

## Handshake, identidade e reconexão

WebSocket: `/api/rooms-sync/{roomId}`. Antes do upgrade, o servidor exige os
subprotocols oferecidos:

```text
caminho-room-v1
resume.<resumeToken>
client.<Y.Doc.clientID>
```

O provider fixado aceita a opção `protocols`. O servidor seleciona/ecoá apenas
`caminho-room-v1`; não repete o token na resposta. A credencial não vai na URL.
Nenhum byte CRDT é processado antes da validação da participação. Não há
criação automática de sala por WebSocket nem por consulta de um ID desconhecido.

- `participantId`: participação temporária, restrita à sala.
- `connectionId`: cada admissão de conexão, muda na retomada.
- `clientID`: identidade interna do documento Yjs no navegador, declarada no
  handshake e vinculada à participação no servidor.
- `instanceId`: distingue a instância da sala; reinicialização não restaura IDs.

Uma participação tem no máximo uma conexão corrente. A nova substitui a antiga
e remove seu cursor. O release atrasado da antiga compara a conexão e não apaga
a nova. Conexões antigas/retirando também contam para a cota global: durante
saturação, a retomada pode receber 429 até que haja capacidade.

A participação desconectada pode ser retomada por 5 minutos, mediante posse do
token. O navegador mantém o mesmo Y.Doc e provider ao reconectar, para mesclar
edições offline sem substituir o texto. A página mantém credenciais só em
memória por aba, não em storage compartilhado. Recarregar a página exige entrar
novamente; a participação anterior expira depois. Copiar um token permite
retomar/substituir aquela sessão: ele não comprova identidade real.

O provider v2 tenta reconectar automaticamente em falhas transitórias. Close
4001 (substituição/encerramento) interrompe essa tentativa, permitindo retomada
manual. Close 4409 (mensagem inválida/cota recusada) ou 1009 (mensagem grande)
exige uma réplica nova, conforme a recuperação abaixo. 401/404 na consulta
também interrompe o provider e mostra instrução para entrar novamente. Copie o
texto offline antes de sair de uma sala expirada.

## Presença e integridade

Todos editam ao mesmo tempo. Cada sala contém Y.Text `source` mantido no Go.
`disableBc: true` força a comunicação pelo servidor durante a validação.

O gerenciador fornece a lista e os nomes. Awareness transmite cursor/seleção,
mas o servidor substitui `user` pelos dados canônicos (nome, cor, participantId)
e encaminha somente o cursor do clientID vinculado à conexão. Entradas de outros
clientIDs são ignoradas, inclusive nulls e relógios maiores. Isso é necessário
porque y-websocket ecoa awareness recebida. Esses ecos não podem remover,
avançar o relógio ou personificar outro participante.

Ao encerrar uma conexão, o servidor emite o tombstone de seu cursor com o relógio
correto; a remoção é idempotente. O registro de ownership fica limitado a 256
clientIDs por sala até sua expiração, evitando reutilização indevida de IDs
antigos por outra participação. Nomes duplicados recebem IDs e cores distintos
entre as participações presentes no registro.

O Document serializa os métodos públicos do ygo. Não chama apply dentro de
Transact, não registra callbacks que voltem ao Manager e não acessa documento
destruído. A ordem dos locks é Manager → Document → ygo; transporte não é chamado
enquanto esses locks estão presos. A lista e o texto consultados são uma leitura
coerente do estado administrado. O snapshot de execução é capturado sob esses
mesmos locks, sem mantê-los durante a interpretação ou transporte.

## Entradas e execução compartilhadas

Todas as rotas abaixo exigem `Authorization: Bearer <resumeToken>`, inclusive
consultas. Qualquer participação válida pode salvar entradas, executar ou
cancelar; não há papéis, autenticação de contas ou identidade verificada.
O WebSocket permanece responsável por código e awareness. As entradas usam
HTTP com revisão esperada, não outro documento CRDT.

| Método e rota (prefixo `/api/rooms/{roomId}`) | Resposta |
| --- | --- |
| GET `/inputs` | 200 `{revision, inputs}` |
| PUT `/inputs` | 200 lista substituída e nova revisão |
| POST `/executions` | 202 status inicial + Location do resultado |
| GET `/executions` | 200 `{execution: status}` ou `{execution: null}` |
| GET `/executions/{executionId}` | 200 `{status, snapshot, result}` |
| POST `/executions/{executionId}/cancel` | 200 status; não recebe corpo |

### Entradas com revisão

Uma sala começa com `{"revision":0,"inputs":[]}`. PUT exige ambos os campos:

```json
{"revision":0,"inputs":["5","","  texto com espaços\ne outra linha  "]}
```

O servidor compara e substitui atomicamente; cada PUT aceito incrementa a
revisão, mesmo para conteúdo idêntico. Uma revisão desatualizada retorna 409
`inputs_revision_conflict`, sem mudar a lista. Consulte GET e resolva o conflito
antes de tentar novamente. A interface preserva o rascunho local e oferece
**Descartar rascunho e recarregar entradas**; não sobrescreve edições concorrentes
automaticamente. Revisões menores recebidas atrasadas são ignoradas.

`[]` significa nenhuma leitura disponível; `[""]` fornece uma leitura vazia.
Strings não recebem trim, conversão, interpolação ou separação por linhas.
Ordem, espaços, Unicode e quebras de linha são preservados. Cotas: 256 entradas,
4.096 bytes por item e 65.536 bytes somados, após decodificar o JSON. Null na
lista ou em um item, tipos incorretos, campos desconhecidos e JSON adicional são
rejeitados com 400. Excesso de quantidade, item ou soma retorna 413 com
`too_many_inputs`, `input_too_large` ou `inputs_too_large`.

### Captura e sincronização antes de executar

POST não aceita um campo `source` para substituir o documento. Exige:

```json
{"expectedSource":"var valor: numero\nleia valor\nexiba valor * 2","inputsRevision":1}
```

`expectedSource` é somente uma comparação textual exata com o texto atual no
Go. Um provider inicialmente sincronizado pode ainda ter edições em trânsito;
se o código local esperado diferir, o servidor retorna 409 `source_conflict`,
sem executar uma versão antiga. Aguarde a convergência e tente novamente. A
interface captura o Y.Text no clique, desabilita início enquanto desconectada
ou com réplica recusada e não executa com rascunho de entradas não salvo.
Se a revisão das entradas divergir, retorna 409 `inputs_revision_conflict`.

Sob o lock do gerenciador e, durante a leitura, o lock do documento, o servidor
verifica expectativas, captura código e cópia das entradas e reserva a vaga.
Essa leitura é o ponto de captura consistente. Só o código materializado no Go
é executado. O snapshot tem `source`, seu `sourceHash` SHA-256, `inputs` e
`inputsRevision`; junto ao ID único identifica exatamente a versão executada.
O texto esperado não é uma prova de autoria nem uma revisão do histórico CRDT.

A goroutine executa fora dos locks. Edição de código e salvamento de entradas
continuam disponíveis; afetam apenas a próxima execução. Há uma execução ativa
por sala, inclusive enquanto `cancelling`; outra solicitação recebe 409
`execution_active`. O início aceito retorna 202 e Location imediatamente, sem
esperar análise/interpretação. Erros da linguagem são resultados da execução,
não rejeições HTTP do início.

### Status leve, resultado e retenção

O status contém `id`, `state` (`running`, `cancelling`, `finished`),
`participantId`, `participantName`, `createdAt`, `finishedAt` (null enquanto
ativa) e, quando aplicável, `cancellationReason`. Datas são UTC em RFC 3339.
`finished` indica término, não sucesso: consulte `result.succeeded`.
O GET da coleção retorna somente status, sem código, entradas, eventos ou
snapshot. O GET por ID retorna snapshot e `result: null` enquanto ativa; ao
terminar retorna o resultado completo com o mesmo DTO de `/api/execute`:

- `output`, com espaços e quebras de linha;
- `lexicalDiagnostics`, `syntacticDiagnostics`, `semanticDiagnostics`,
  `runtimeDiagnostics` e eventos projetados em ordem;
- `started`, `succeeded`, `cancelled`, `inputsConsumed`, `inputsRemaining`;
- `error` público quando houver falha do host, entrada esgotada ou cota.

O gerenciador toma uma cópia profunda do resultado antes de publicá-lo e
devolve outra cópia independente em cada consulta Go. Isso inclui as quatro
coleções de diagnósticos, a lista de eventos e seus payloads: valores opcionais,
iteradores, operandos e coleções aninhadas. A cópia dos DTOs fica no pacote HTTP,
sem dependência inversa de `rooms`/`execution`. Projeções Go próprias devem
fornecer uma cópia tipada pelo contrato `execution.EventCloner`; valores
mutáveis desconhecidos não são compartilhados silenciosamente. Uma falha de
cópia é uma falha de integração, preservando a saída, diagnósticos e prefixo de
eventos já copiado com segurança.

O produtor deve manter os dados estáveis durante a transferência para o
gerenciador; referências retidas deixam de afetar a sala após a publicação.
A exceção deliberada é o objeto de erro Go: ele não é clonado, preservando
identidade e `errors.Is`/`errors.As`, e deve ser tratado como imutável por
produtores e consumidores. O erro nunca é serializado diretamente no HTTP.

O consumo é dinâmico por execução; uma entrada entregue conta mesmo que a
conversão falhe. `input_exhausted` preserva saída e eventos parciais. O resultado
completo é consultado com 200, inclusive para linguagem inválida, limites ou
cancelamento; os status 422/408 da execução individual continuam inalterados.
Não há streaming de eventos. A interface consulta status/entradas a cada cerca
de 700 ms, sequencialmente, sem polling sobreposto; busca o resultado completo
uma vez ao observar o término, ou por ação explícita em Consultar snapshot
(também disponível enquanto ativa). Respostas antigas são descartadas por sequência
e ID. Quem reconecta pode consultar o mesmo resultado.

Somente a execução atual/última é retida. Ao iniciar outra, o ID antigo passa a
retornar 404 `room_execution_not_found`, inclusive no cancelamento. Não há
histórico, retomada ou persistência de execução. Expirar/reiniciar elimina a
sala e seus resultados.

### Cancelamento, prazo e encerramento

O contexto pertence à execução da sala, nunca à requisição de início. Sair,
perder WebSocket ou fechar a requisição não cancela o programa. Qualquer
participação válida pode cancelar o ID atual; repetir a solicitação é
idempotente (também se já terminou). Um ID antigo nunca cancela uma execução
nova. O estado fica `cancelling` até o serviço retornar e o resultado ser
publicado sob o lock; somente então a vaga é liberada. Cancelamento tardio não
reclassifica resultado já concluído com sucesso. Um prazo já expirado mantém
`deadline_exceeded` mesmo se for solicitado cancelamento depois.

Prazo cooperativo: dois segundos. Cotas por execução: saída de 65.536 bytes,
2.048 eventos e 262.144 bytes de eventos JSON, mantendo a precedência de erros
do serviço individual (cotas de saída/eventos antes de cancelamento, depois
entrada esgotada/falha do host). Resultados e causas parciais são preservados.
`cancellationReason` diferencia `cancelled`, `deadline_exceeded`,
`room_expired` e `server_shutdown` quando o resultado é cancelado.

Lex, Parse e Analyze continuam não canceláveis. O prazo não é um teto rígido de
CPU; análise pode terminar após ele e ainda retornar diagnósticos de validação.
Sem isolamento de processo, uma fase não cooperativa pode atrasar o término e
o encerramento além de cinco segundos. Não há execução sob transação SQLite.

Expiração e Stop bloqueiam admissões, solicitam cancelamento e fecham o CRDT e
WebSockets. O worker usa somente strings/cópias do snapshot, sem acessar o
documento descartado. Seu registro permanece vivo até retornar. Shutdown espera
workers e transporte antes de concluir a coordenação existente e fechar o
banco. No máximo oito workers globais, contando salas expiradas ainda
terminando, evitam que a criação de salas libere vagas prematuramente.

PUT de entradas e POST de execução exigem application/json e UTF-8 válido,
com corpo máximo de 131.072 bytes recebidos, incluindo sintaxe e escapes.
Atender às cotas decodificadas não dispensa a cota do corpo. Excesso retorna 413
`request_too_large`; código esperado acima de 65.536 bytes, 413
`source_too_large`. JSON inválido retorna 400; mídia incompatível 415; métodos
incorretos 405 com Allow; participação inválida 401; sala inexistente/expirada
404; encerramento ou vagas globais ainda ocupadas 503 `rooms_unavailable`.
Falhas internas retornam 500 sem detalhes. Todos usam `code` e `message`.

Exemplo após criar/entrar e editar o documento pelo editor (ROOM e TOKEN são
variáveis locais; não inclua tokens em URLs ou logs):

```sh
curl -H "Authorization: Bearer $TOKEN" "http://127.0.0.1:8080/api/rooms/$ROOM/inputs"
curl -X PUT -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"revision":0,"inputs":["5"]}' "http://127.0.0.1:8080/api/rooms/$ROOM/inputs"
curl -i -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"expectedSource":"var valor: numero\nleia valor\nexiba valor * 2","inputsRevision":1}' \
  "http://127.0.0.1:8080/api/rooms/$ROOM/executions"
curl -H "Authorization: Bearer $TOKEN" "http://127.0.0.1:8080/api/rooms/$ROOM/executions"
curl -H "Authorization: Bearer $TOKEN" "http://127.0.0.1:8080/api/rooms/$ROOM/executions/$EXECUTION"
curl -X POST -H "Authorization: Bearer $TOKEN" "http://127.0.0.1:8080/api/rooms/$ROOM/executions/$EXECUTION/cancel"
```

## Limites e ciclo de vida

| Recurso | Cota |
| --- | ---: |
| Salas em memória | 8 |
| Conexões admitidas, inclusive substituídas ainda encerrando | 16 |
| Participações por sala, conectadas + desconectadas | 8 |
| Participações desconectadas por sala | no máximo 8, dentro da cota anterior |
| Execuções ativas globais, inclusive expiradas ainda terminando | 8; no máximo 1 por sala |
| Estado CRDT completo codificado em Yjs V1 | 64 KiB (65.536 bytes) |
| Mensagem WebSocket recebida ou enviada, incluindo envelope y-websocket | 256 KiB (262.144 bytes) |
| Fila de envio por conexão | 16 mensagens |
| Mensagens recebidas por conexão | 100/s, burst 200 |
| Itens CRDT pendentes | 4.096 |
| Estado awareness por mensagem/por sala | 2 KiB por entrada / 16 KiB ativos |
| Ownership/metadata de awareness | 256 clientIDs por sala |

Cliente lento é desconectado quando sua fila enche, para ressincronizar. Não
descartamos atualizações arbitrariamente e continuamos declarando esse cliente
sincronizado. Escritas têm prazo de 10 segundos; ping a cada 20 segundos e prazo
de leitura de 60 segundos. O writer e o reader são unidos antes de liberar a
conexão no gerenciador.

Antes de aceitar cada update, o servidor clona o estado completo numa réplica
candidata, aplica o update e codifica o resultado. Somente promove a candidata
se respeitar todas as cotas. Falha de aplicação ou excesso destrói a candidata;
o documento compartilhado continua intacto. Não há
dependência de rollback do ygo. O snapshot inclui estruturas e deleções
pendentes, além dos dados integrados; exclusões também estão sujeitas à cota.

A sincronização responde ao SyncStep1 com o estado completo aceito (SyncStep2),
inclusive na reconexão. No máximo: 65.536 bytes de estado + 1 byte de tipo
y-websocket + 1 byte de tipo sync + 3 bytes de tamanho = **65.541 bytes**.
O servidor verifica também o tamanho do envelope real e de seu SyncStep1 antes
de promover a candidata. Assim, qualquer estado aceito cabe numa mensagem para
novos participantes e participantes reconectando, sem fragmentação própria.
As cotas de mensagem medem o payload WebSocket, incluindo framing y-websocket,
sem os cabeçalhos de transporte WebSocket. Filas e writer fiscalizam a mesma
cota de envio. A margem de 64 KiB para 256 KiB é deliberadamente conservadora
para este protótipo de até oito participações.

Não há orçamento cumulativo de tráfego: o total de bytes de updates aceitos ao
longo da vida da sala pode ultrapassar 2 MiB. Alterações continuam permitidas
enquanto o estado resultante e cada mensagem respeitarem suas cotas, além dos
limites de filas, taxa e conexões. Updates vazios ou duplicados não são
retransmitidos. Tamanho do estado é o snapshot V1 completo; tamanho da mensagem
é cada payload WebSocket com seu envelope. Nenhum deles é a soma do tráfego.

Isso não garante edição, duração, memória ou CPU ilimitadas. Mesmo com texto
visível pequeno, tombstones e metadados podem fazer o estado codificado atingir
64 KiB. A cota de estado também não é um limite rígido de heap: estruturas
internas, decodificação e a candidata possuem overhead. Não há isolamento de
processo nem garantia rígida de CPU/heap contra documentos adversariais. A
expiração de salas vazias continua valendo.

## Recuperação de uma alteração recusada

O editor aplica mudanças localmente antes da resposta do servidor. Uma recusa
4409 ou 1009 fecha a conexão e interrompe o reenvio automático. A página mostra
explicitamente que a alteração não foi aceita, bloqueia a edição/reconexão da
réplica recusada e preserva o texto local num campo selecionável, com botão para
copiar. Não descarta o texto silenciosamente. A mesma regra vale para alterações
offline que excedam a cota quando forem enviadas no retorno.

**Recarregar estado aceito pelo servidor** é uma ação explícita: destrói o
provider e a réplica recusados e cria um Y.Doc vazio com outro clientID, usando a
mesma participação válida. O protocolo carrega o documento Go, sem reaplicar
updates ou preencher texto a partir da cópia recusada. Essa cópia textual
permanece disponível para copiar mesmo após a recuperação. O botão Reconectar
comum fica bloqueado enquanto a réplica estiver recusada, evitando o ciclo de
recusa/reenvio. A recuperação não retoma alterações rejeitadas nem aumenta
cotas. O limite de 64 KiB considera todo o estado CRDT, não somente o texto.

O texto preservado e as credenciais ficam somente na memória da aba; fechar ou
recarregar a página elimina essa cópia. Copie antes. Se a participação expirar,
será necessário entrar novamente pelo código (se a sala ainda existir).

Sala sem conexões expira após 15 minutos. Criar uma sala inicia a contagem;
entrar antes da expiração reinicia o prazo para permitir conexão. Conectar zera
o estado de sala vazia; última desconexão/saída inicia a contagem novamente.
O sweep roda a cada 10 segundos e também antes das operações: uma requisição
atrasada não revive uma sala expirada. Ao expirar, participações são invalidadas
e o documento é destruído. Reiniciar a API elimina todas as salas.

No encerramento de cmd/api, bloqueamos admissões HTTP e o gerenciador, fechamos
WebSockets, paramos manutenção e aguardamos readers/writers e handlers antes
de fechar o SQLite. http.Server.Shutdown sozinho não fecha conexões hijacked.
As limitações anteriores da análise não cancelável do interpretador continuam.

## Uso e validação

Terminal 1, em backend/:

```sh
go run ./cmd/api
```

Terminal 2, em frontend/:

```sh
bun install --frozen-lockfile
bun run dev --host 127.0.0.1 --port 5173 --strictPort
```

Abra `http://127.0.0.1:5173/collab-proof.html` numa janela normal e outra
privativa. Informe um nome e crie uma sala na primeira; entre com o código na
segunda. Edite simultaneamente, observe lista/cursores, desconecte e reconecte.
Sair invalida a credencial só daquele participante. Nomes são demonstrativos;
não há autenticação, papéis nem permissões de professor.

Para testar o fluxo, use em uma das abas:

```caminho
var valor: numero
leia valor
exiba valor * 2
```

Adicione uma entrada `5`, salve e execute: ambas as abas devem mostrar `10`
com quebra de linha e o mesmo ID. Abra o snapshot. Edite a entrada para `8` e
salve na outra aba; nova execução deve mostrar `16`, com ID novo. Para observar
conflito, edite as entradas nas duas abas antes de salvar uma delas: a outra
preserva seu rascunho e pede recarga explícita. É possível cancelar pela outra
aba, mas programas curtos ou laços que atinjam cotas podem terminar antes do
clique. Desconecte/reconecte para consultar o último resultado.

Testes:

```sh
# backend
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
# frontend
bun test
bun run test:collab  # regressão da prova original, mesmo núcleo/transporte
bun run test:rooms   # cmd/api, banco e binário temporários, -race, Yjs real
bun run test:collab:browser # requer Firefox e os dois terminais acima
bun run build
```

O teste gerenciado repete convergência, exclusões/Unicode, edição offline,
reconexões e isolamento; acrescenta nomes iguais, presença canônica,
substituição e saída. Testes Go exercitam prazos com relógio interno controlado,
tokens inválidos, IDs inexistentes, quotas, awareness hostil, filas lentas e
encerramento com conexões reais. O teste Firefox usa dois user contexts
isolados com WebDriver BiDi, digitação real, lista, proxy, consulta do texto,
reconexão e saída. Bancos de teste são temporários.

As regressões das cotas verificam estado próximo de 64 KiB recebido por novo
cliente e na reconexão, recusa sem mutação, clone com dependências pendentes,
exclusões/Unicode, updates duplicados e tamanho do envelope. Uma sequência de
72 substituições alternadas entre duas réplicas ultrapassa 2 MiB de updates
incrementais aceitos, sem desativar cotas: cada mensagem fica abaixo de 256 KiB
e o estado permanece abaixo de 64 KiB, continuando a aceitar alterações. Os
clientes reais Yjs repetem esse cenário pelo provider e WebSocket, conferindo
convergência com o Go a cada alteração e após reconectar. Verificam também
recusa online/offline, close 1009,
interrupção do reenvio e convergência após criação de réplica nova. O teste de
navegador também cobre recusa de edição offline, campo de cópia preservado,
bloqueio da reconexão antiga e recuperação explícita sem alteração do servidor.

As regressões de execução usam canais para controlar admissão simultânea,
cancelamento e término; cobrem snapshots, revisões, edição durante execução,
saída do solicitante, cancelamento antigo, prazo, cotas, isolamento, expiração e
espera no encerramento. O fluxo Yjs real cobre divergência offline/Go, entradas
revisadas, resultados compartilhados, leia, diagnóstico e reconexão. O Firefox
verifica duas sessões, conflitos de rascunho, IDs/resultados comuns e snapshot.
