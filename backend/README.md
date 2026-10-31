# Backend da Plataforma Caminho

API Go local do protótipo funcional Caminho. Implementa:

- execução individual com entradas previamente fornecidas;
- persistência de programas: salvar, listar, reabrir, substituir e excluir;
- desafios com casos visíveis, edição, arquivamento e reativação;
- tentativas com snapshot e avaliação automática persistida;
- parecer manual independente do resultado automático;
- edição simultânea com participantes, cursores e reconexão;
- entradas e execução compartilhadas, com snapshot, resultado e cancelamento comuns.

Não há contas, autenticação de usuários ou papéis de professor/aluno. Dados
persistidos são compartilhados pelos clientes com acesso à API. A credencial
temporária de uma sala comprova somente a posse daquela participação, não a
identidade real da pessoa. O protótipo não está preparado para exposição pública.

Este é o guia de entrada. Detalhes de protocolo, presença, recuperação e execução
compartilhada estão em [docs/rooms.md](docs/rooms.md). O harness original está
documentado em [docs/collab-proof.md](docs/collab-proof.md).

## Organização e módulos

Árvore resumida de produção; os testes permanecem junto dos pacotes:

```text
backend/
├── cmd/
│   ├── api/{main.go,lifecycle.go}
│   └── collab-proof/main.go
├── internal/
│   ├── database/
│   │   ├── sqlite.go
│   │   ├── migrations.go
│   │   └── migrations/
│   │       ├── 001_create_programs.sql
│   │       ├── 002_create_challenges.sql
│   │       ├── 003_create_attempts.sql
│   │       └── 004_add_attempt_reviews.sql
│   ├── execution/
│   ├── programs/
│   ├── challenges/
│   ├── attempts/
│   ├── rooms/
│   ├── httpapi/
│   └── collabproof/
├── docs/{rooms.md,collab-proof.md}
├── data/                         # banco local, não versionado
├── go.mod
├── go.sum
└── README.md
```

| Componente | Responsabilidade |
| --- | --- |
| `cmd/api` | Flags, banco/stores compartilhados, recuperação de tentativas, salas, HTTP e encerramento. |
| `cmd/collab-proof` | Harness local original, sem SQLite; desnecessário para usar as salas de `cmd/api`. |
| `internal/database` | Conexão/pool e histórico único de migrações SQLite embutidas. |
| `internal/execution` | Integração com `caminho.Run`, entradas, coleta, cotas, classificação de erros e cópia de resultados. |
| `internal/programs` | Modelo e persistência dos programas. |
| `internal/challenges` | Desafios, casos ordenados e leitura/gravação atômicas. |
| `internal/attempts` | Snapshots, avaliação sequencial, progresso, recuperação e pareceres. |
| `internal/rooms` | Estado em memória, documento Go, participantes, presença, revisões de entradas e ciclo da execução. |
| `internal/httpapi` | Rotas, JSON, validação, status, DTOs e transporte WebSocket compartilhado. |
| `internal/collabproof` | Adaptador do harness antigo, reutilizando documento e transporte das salas. |

Execução e persistência não importam `httpapi`. A projeção JSON dos eventos
pertence ao HTTP; `execution` recebe essa projeção para fiscalizar sua cota.

O módulo `github.com/ppp16bit/tcc-project/backend` importa a fachada pública
`github.com/ppp16bit/tcc-project`, definida em
[../caminho/caminho.go](../caminho/caminho.go). Não importa `internal/language`.
O `go.mod` usa `require ... v0.0.0` e
`replace github.com/ppp16bit/tcc-project => ../caminho`: mantenha as pastas irmãs.
A versão é um marcador local, sem exigir publicação do Caminho ou `go.work`.
As demais dependências precisam estar no cache ou ser baixadas.

## Requisitos e inicialização

- Go **1.24.4**, declarado nos dois módulos Go.
- Driver **modernc.org/sqlite v1.46.1**, sem exigir CGO para o servidor normal.
- Para interface/testes Yjs: **Bun 1.4.4**, declarado no `package.json`.
  As versões colaborativas fixadas estão em [docs/rooms.md](docs/rooms.md).
- Os exemplos usam `curl` e **jq**; não são dependências do servidor.

A partir de `backend/`:

```sh
go run ./cmd/api
```

| Flag | Padrão | Uso |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Endereço TCP de HTTP/WebSocket. Use loopback no protótipo. |
| `-db` | `data/caminho.db` | Caminho SQLite, relativo ao diretório de trabalho ou absoluto. |
| `-h` | — | Ajuda das flags. |

O diretório do banco é criado quando necessário. Preparação e recuperação usam
contexto de inicialização de dez segundos; falha impede servir HTTP. `-addr`
permite outro endereço, mas não acrescenta proteções para publicação na internet.

Para demonstração isolada, sem tocar no banco habitual:

```sh
# Em backend/; conserve DEMO_DIR para reiniciar usando o mesmo banco.
DEMO_DIR=$(mktemp -d)
go run ./cmd/api -addr 127.0.0.1:8080 -db "$DEMO_DIR/caminho.db"
```

`Ctrl+C` ou `SIGTERM` bloqueia admissões, solicita cancelamento das execuções
das salas, fecha WebSockets e interrompe a manutenção. O HTTP recebe cinco
segundos para encerramento gracioso. Se falhar, o contexto-base é cancelado e
as conexões restantes são fechadas explicitamente. Handlers e workers são
aguardados antes de fechar o banco. A espera pode ultrapassar cinco segundos:
`Server.Close` não espera handlers e as fases de análise não são canceláveis.

Em outro terminal, a partir de `frontend/`:

```sh
bun install --frozen-lockfile
bun run dev --host 127.0.0.1 --port 5173 --strictPort
```

Abra `http://127.0.0.1:5173/` para execução individual ou
`http://127.0.0.1:5173/collab-proof.html` para a sala de testes. O proxy de
desenvolvimento do Vite encaminha `/api`, inclusive WebSocket, para
`http://127.0.0.1:8080`. Se alterar `-addr`, ajuste o alvo em
[../frontend/vite.config.ts](../frontend/vite.config.ts). O backend não serve a
interface; o proxy descrito é o do servidor de desenvolvimento. Os controles
visuais de persistência permanecem adiados para o frontend definitivo.

## Contratos HTTP

Gravações JSON exigem `Content-Type: application/json`, um único objeto, UTF-8
válido e somente campos conhecidos. Campos obrigatórios não aceitam `null`;
entradas rejeitam `null` e `[null]`. IDs e datas são controlados pelo servidor.
UTF-8 inválido retorna `400 invalid_json`; U+FFFD legitimamente codificado é
aceito. O corpo é limitado antes da decodificação. Datas são UTC em RFC 3339,
podendo incluir frações de segundo.

Erros simples dos handlers usam `{"code":"...","message":"..."}`. Resultados
completos de execução usam `error: {code, message}` quando aplicável. Erros Go,
SQL e caminhos locais não são expostos ao cliente. Durante o encerramento, a
barreira externa de admissão pode responder `503` com texto `Servidor encerrando`,
antes dos handlers JSON.

| Situação | Contrato |
| --- | --- |
| JSON/validação inválidos | `400`: por exemplo `invalid_json`, `missing_source`, `invalid_inputs`, `invalid_pagination`. |
| Corpo/campo acima da cota | `413`: `request_too_large`, `source_too_large`, `too_many_inputs`, `input_too_large`, `inputs_too_large`, ou código específico do campo. |
| Mídia incompatível | `415 unsupported_media_type`. |
| Método incorreto | `405 method_not_allowed`, com `Allow`, nas rotas da API. |
| Erro do programa Caminho | Diagnósticos no resultado; distinto de requisição inválida ou falha interna. |
| Conflito de estado | `409` com código específico; entradas da sala não são sobrescritas silenciosamente. |
| Falha interna | `500 internal_error`, ou código de execução/persistência descrito abaixo. |

### Execução individual

| Método | Rota | Finalidade | Principais respostas |
| --- | --- | --- | --- |
| POST | `/api/execute` | Executar `{source, inputs?}` na própria requisição. | `200` resultado, inclusive diagnósticos; `422` entradas esgotadas/cotas; `408` cancelamento/prazo; `500` integração. |

`source` é obrigatório e pode ser vazio. `inputs` ausente equivale a `[]`.
Cada `leia` efetivo consome uma string na ordem dinâmica; ramos ignorados não
consomem e laços consomem entradas sucessivas. Não há trim, interpolação,
conversão ou divisão por linhas no backend. `[]` e `[""]` são distintos.
A conversão para `numero`, `texto` ou `logico` pertence ao interpretador.
Entradas são fornecidas antes de executar, sem interação ou retomada no meio.

O resultado contém `output`, `lexicalDiagnostics`, `syntacticDiagnostics`,
`semanticDiagnostics`, `runtimeDiagnostics`, `events`, `started`, `succeeded`,
`cancelled`, `inputsConsumed`, `inputsRemaining` e `error` opcional. Diagnósticos
têm `message`, `line`, `column`; coleções são arrays mesmo vazias. Uma entrada
entregue conta como consumida mesmo se a conversão falhar. Erros de análise
deixam consumo zero; entradas excedentes não invalidam o programa.

`output` preserva ordem, espaços e quebras de `Host.Write`. Eventos preservam
a ordem de `Host.Emit`, com `{category, position, data?}`, sem AST ou structs
internos. Valores usam `{type, value}`. A projeção por categoria está em
[events.go](internal/httpapi/events.go); clientes devem tolerar categorias
futuras e dados opcionais. Explicações não são adicionadas à saída.

`422 input_exhausted` preserva efeitos parciais e substitui `input_unavailable`.
`output_limit_exceeded` e `event_limit_exceeded` também retornam `422` completo.
Cancelamento retorna `408` com `error.code = "cancelled"`; uma desconexão pode
impedir a entrega. Falha inesperada do host retorna `500` com `execution_error`
no resultado completo. Erros normais da linguagem ficam nos diagnósticos, com `200`.

### Programas

| Método | Rota | Finalidade | Principais respostas |
| --- | --- | --- | --- |
| POST | `/api/programs` | Salvar `{name, source, inputs?}`. | `201` completo e `Location`. |
| GET | `/api/programs` | Listar resumos paginados. | `200`; `400` paginação. |
| GET | `/api/programs/{id}` | Reabrir completo. | `200`; `404 program_not_found`. |
| PUT | `/api/programs/{id}` | Substituir nome, código e entradas. | `200`; `404 program_not_found`. |
| DELETE | `/api/programs/{id}` | Excluir. | `204` sem corpo; `404 program_not_found`. |

`name`: 1 a 100 caracteres Unicode após trim externo; nomes repetidos permitidos.
`source` é obrigatório, mas pode ser vazio ou inválido: salvar não executa nem
analisa código. `inputs` ausente equivale a `[]`, inclusive no PUT. Código e
entradas são preservados. PUT mantém `id`/`createdAt`, atualiza `updatedAt` e
adota última gravação prevalecente, sem detecção de conflitos.

### Desafios

| Método | Rota | Finalidade | Principais respostas |
| --- | --- | --- | --- |
| POST | `/api/challenges` | Criar `{title, description, initialSource, testCases}` como `active`. | `201` completo e `Location`. |
| GET | `/api/challenges` | Listar resumos com `status=active\|archived\|all` (padrão `active`). | `200`; `400` parâmetros. |
| GET | `/api/challenges/{id}` | Consultar completo, inclusive arquivado. | `200`; `404 challenge_not_found`. |
| PUT | `/api/challenges/{id}` | Substituir conteúdo e casos atomicamente. | `200`; `404 challenge_not_found`. |
| PATCH | `/api/challenges/{id}/status` | Receber somente `{"status":"active"}` ou `{"status":"archived"}`. | `200`; `400 invalid_status`; `404 challenge_not_found`. |

`title`: 1 a 100 caracteres Unicode após trim. `description`: obrigatória, não
somente espaços, preservada integralmente. `initialSource`: obrigatório, mas
pode ser vazio ou incompleto. Cada um dos 1 a 20 casos exige `inputs` (inclusive
`[]`) e `expectedOutput` (inclusive `""`). Todos os casos são visíveis e ordenados.
Salvar não executa nem analisa código. PUT mantém `id`, `createdAt` e status;
editar arquivado não reativa. Repetir status não muda `updatedAt`. Não há exclusão.

### Tentativas e avaliação automática

| Método | Rota | Finalidade | Principais respostas |
| --- | --- | --- | --- |
| POST | `/api/challenges/{id}/attempts` | Receber somente `{source}` e avaliar sincronicamente. | `201` finalizada/persistida + `Location`; `404 challenge_not_found`; `409 challenge_archived`; `408` interrupção; `500` persistência. |
| GET | `/api/challenges/{id}/attempts` | Listar resumos paginados. | `200`; `404 challenge_not_found`; `400` paginação. |
| GET | `/api/attempts/{id}` | Consultar tentativa, snapshot, resultados e parecer. | `200`; `404 attempt_not_found`. |

Cada submissão cria outro ID e guarda `source`, `challengeId`, `snapshot`
completo, `state`, `results`, `passedCount`, `totalCount`, `createdAt`,
`completedAt`, `interruptionReason` quando presente e `review`. A leitura do
snapshot é transacional e consistente; edições futuras não o alteram. Desafio
arquivado no snapshot consultado recusa novas submissões.

Casos executam sequencialmente em ambientes independentes. `passed` exige
execução bem-sucedida e igualdade textual exata de toda a saída com a esperada:
sem trim ou normalização. Diagnósticos/eventos não participam da comparação.
`exiba 10` produz `"10\n"`, não `"10"`.

Estados por caso: `passed`, `wrong_output`, `execution_error`, `limit_exceeded`,
`cancelled`, `not_run`. Erros de análise podem marcar os seguintes como
`not_run`, pois o código é o mesmo (`analysis_error`). Conversão inválida ou
entrada insuficiente reprova o caso, sem invalidar o transporte da submissão.
`201` também vale quando todos reprovam. Saída parcial, diagnósticos por etapa,
erros públicos e contadores são persistidos; eventos são fiscalizados, mas não
persistidos.

A tentativa começa `running`. Término pode produzir `completed` com casos
reprovados. Cancelamento da requisição ou prazo total produz `interrupted`:
`408` com tentativa completa, ID e erro `cancelled` ou `evaluation_timeout`, se
a resposta ainda puder ser entregue. Timeout individual produz caso `cancelled`
com `case_timeout`, sem cancelar os próximos. Se cota e cancelamento coincidirem,
o caso mantém `limit_exceeded` e o erro da cota; a tentativa registra a interrupção geral.

Progresso é gravado em operações curtas, sem transação durante a interpretação.
Cancelamento observado até a decisão de finalizar interrompe a tentativa.
A gravação final usa contexto de limpeza independente de até cinco segundos;
a conclusão só é confirmada pelo commit. Cancelamento posterior não a
reclassifica. Falhas de progresso/conclusão retornam
`500 attempt_persistence_failed` com `attemptId`, sem sucesso falso; o registro
pode permanecer `running` até recuperação.

`failed` é aceito pelo modelo/banco e pode receber parecer, mas o avaliador
atual não possui transição automática para ele. Interrupções usam `interrupted`.

### Pareceres manuais

| Método | Rota | Finalidade | Principais respostas |
| --- | --- | --- | --- |
| PUT | `/api/attempts/{id}/review` | Criar/substituir `{reviewerName, comment, verdict}`. | Primeira gravação `201` + `Location`; atualização `200`; `409 attempt_not_finished`; `404 attempt_not_found`. |
| GET | `/api/attempts/{id}/review` | Consultar parecer atual. | `200`; `404 attempt_not_found` ou `review_not_found`. |

Um parecer por tentativa, sem histórico/exclusão. `reviewerName`: 1 a 100
caracteres Unicode após trim. `comment`: obrigatório, não somente espaços,
conteúdo preservado. `verdict`: `approved` ou `needs_revision`. Inclui
`attemptId`, `createdAt`, `updatedAt`; atualização preserva `createdAt`.
Gravações concorrentes mantêm unicidade e última gravação serializada.

`completed`, `interrupted` e `failed` podem receber parecer; `running` não.
`approved` independe da aprovação automática e não modifica código, snapshot,
resultados, totais ou estado. A tentativa inclui `review: null` quando ausente.
Qualquer cliente da API pode registrá-lo; o nome não comprova autoria ou papel
de professor. Não há notas ou rubricas.

### Salas e execução compartilhada

Rotas por `roomId` exigem `Authorization: Bearer <resumeToken>`, exceto o
WebSocket, que usa subprotocols conforme [o handshake](docs/rooms.md#handshake-identidade-e-reconexão).
Criar/entrar não exige credencial anterior. Tokens não devem ir em URLs ou logs.

| Método | Rota | Finalidade | Principais respostas |
| --- | --- | --- | --- |
| POST | `/api/rooms` | Criar sala vazia, sem corpo. | `201` `{roomId, accessCode, instanceId}` + `Location`. |
| POST | `/api/rooms/join` | Entrar com `{accessCode, name}`. | `200` `{roomId, instanceId, participantId, resumeToken, name, color}`. |
| GET | `/api/rooms/{roomId}` | Consultar identidade, código Go e participantes. | `200`, com `source` e `participants`. |
| POST | `/api/rooms/{roomId}/leave` | Invalidar participação e fechar sua conexão. | `204`. |
| GET (WS) | `/api/rooms-sync/{roomId}` | Sincronização Yjs/awareness após validar participação. | `101` upgrade; não cria sala desconhecida. |
| GET | `/api/rooms/{roomId}/inputs` | Consultar entradas. | `200` `{revision, inputs}`. |
| PUT | `/api/rooms/{roomId}/inputs` | Substituir `{revision, inputs}` atomicamente. | `200`, nova revisão; `409 inputs_revision_conflict`. |
| POST | `/api/rooms/{roomId}/executions` | Iniciar com `{expectedSource, inputsRevision}`. | `202` status + `Location`; `409 source_conflict`, `inputs_revision_conflict` ou `execution_active`. |
| GET | `/api/rooms/{roomId}/executions` | Consultar somente status atual/último. | `200` `{execution: status}` ou `{execution: null}`. |
| GET | `/api/rooms/{roomId}/executions/{executionId}` | Consultar `{status, snapshot, result}`. | `200`, `result: null` enquanto ativa; `404 room_execution_not_found`. |
| POST | `/api/rooms/{roomId}/executions/{executionId}/cancel` | Cancelar pelo ID, sem corpo. | `200` status; idempotente para a execução retida. |

Erros comuns: `401 invalid_participation`, `404 room_not_found`,
`429 room_limit_exceeded`, `503 rooms_unavailable` durante encerramento ou sem
vaga global de execução. Nome recebe trim e aceita 1 a 100 caracteres Unicode;
nomes repetidos são permitidos. Participação, conexão e clientID Yjs são distintos.
Uma conexão por participação; retomada substitui a antiga sem que seu fechamento
atrasado remova a nova.

Entradas começam em revisão zero e `[]`. PUT incrementa revisão mesmo com
conteúdo idêntico. Conflito exige consultar/resolver; a interface preserva o
rascunho local. `expectedSource` é comparado exatamente ao texto no Go, junto
com `inputsRevision`. Sync inicial do provider não comprova entrega da última
edição. Divergência retorna `409`, sem executar código silenciosamente antigo.

Comparação, captura de código/entradas e reserva da vaga são atômicas. O snapshot
contém `source`, `sourceHash` SHA-256, `inputs`, `inputsRevision`. Somente esse
código do Go é executado. Edições posteriores valem para a próxima execução;
interpretação/transporte ocorrem fora dos locks. Há uma execução ativa por sala,
inclusive enquanto `cancelling`. Estados: `running`, `cancelling`, `finished`;
este último significa término, não sucesso. Status identifica `id`, participante
solicitante, `createdAt`, `finishedAt` e eventual `cancellationReason`.
Esse motivo pode ser `cancelled`, `deadline_exceeded`, `room_expired` ou
`server_shutdown`; o `error.code` do resultado continua seguindo o serviço individual.

O início é assíncrono, independente do contexto da requisição inicial. Qualquer
participante válido pode cancelar; sair/desconectar não cancela. Cancelamento
antigo não afeta execução nova. Resultado completo reutiliza o DTO individual
e retorna `200` mesmo com erro, cota ou cancelamento; o início aceito é `202`.
Polling é sequencial, usa status leve e descarta respostas antigas. Reconexão
permite consultar o mesmo resultado enquanto retido.

Publicação e consultas Go fazem cópia profunda de diagnósticos, eventos e
payloads mutáveis; snapshots também copiam entradas. Alterar a cópia não muda
a sala. A exceção é o objeto de erro Go, preservado para `errors.Is`/`errors.As`
e tratado como imutável; não é serializado diretamente. Detalhes de reconexão,
cursores, recuperação e ciclo de vida: [docs/rooms.md](docs/rooms.md).

### Paginação

Programas, desafios e tentativas retornam `{items, limit, offset}`, com `items`
sempre array. `limit` padrão 20, de 1 a 100; `offset` padrão zero, não negativo.
Parâmetros desconhecidos, repetidos, vazios ou inválidos retornam
`400 invalid_pagination`. Programas/desafios ordenam por `updatedAt` decrescente;
tentativas por `createdAt` decrescente; desempate por `id` crescente.
Resumos não incluem código, entradas, descrição completa, casos ou resultados.
Desafios incluem `testCaseCount`; tentativas incluem estado e totais.

## Exemplos HTTP reproduzíveis

Em outro terminal, com API disponível, use shell POSIX, `curl` com
`--fail-with-body` e `jq`. IDs/credenciais são extraídos das respostas.
`jq --arg` evita concatenação de JSON e preserva código/quebras de linha.

### Executar, salvar e reabrir

```sh
API=http://127.0.0.1:8080
SOURCE='var valor: numero
leia valor
exiba valor * 2'

jq -n --arg source "$SOURCE" '{source:$source, inputs:["5"]}' |
  curl --fail-with-body -sS "$API/api/execute" \
    -H 'Content-Type: application/json' --data-binary @- | jq
# output: "10\n", inputsConsumed: 1, inputsRemaining: 0, succeeded: true

PROGRAM=$(jq -n --arg source "$SOURCE" \
  '{name:"Dobro", source:$source, inputs:["5"]}' |
  curl --fail-with-body -sS "$API/api/programs" \
    -H 'Content-Type: application/json' --data-binary @-)
PROGRAM_ID=$(printf '%s\n' "$PROGRAM" | jq -er '.id')
curl --fail-with-body -sS "$API/api/programs/$PROGRAM_ID" | jq
curl --fail-with-body -sS "$API/api/programs?limit=20&offset=0" | jq
```

### Criar desafio, avaliar e registrar parecer

```sh
CHALLENGE=$(jq -n \
  '{title:"Dobro", description:"Leia um valor e mostre seu dobro.",
    initialSource:"", testCases:[
      {inputs:["5"], expectedOutput:"10\n"},
      {inputs:["8"], expectedOutput:"16\n"}]}' |
  curl --fail-with-body -sS "$API/api/challenges" \
    -H 'Content-Type: application/json' --data-binary @-)
CHALLENGE_ID=$(printf '%s\n' "$CHALLENGE" | jq -er '.id')
ATTEMPT=$(jq -n --arg source "$SOURCE" '{source:$source}' |
  curl --fail-with-body -sS "$API/api/challenges/$CHALLENGE_ID/attempts" \
    -H 'Content-Type: application/json' --data-binary @-)
ATTEMPT_ID=$(printf '%s\n' "$ATTEMPT" | jq -er '.id')
curl --fail-with-body -sS "$API/api/attempts/$ATTEMPT_ID" | jq
# state: completed, passedCount: 2, totalCount: 2, review: null

curl --fail-with-body -sS -X PUT "$API/api/attempts/$ATTEMPT_ID/review" \
  -H 'Content-Type: application/json' \
  --data-binary '{"reviewerName":"Ana","comment":"Explique a multiplicação usada.","verdict":"approved"}' | jq
curl --fail-with-body -sS "$API/api/attempts/$ATTEMPT_ID/review" | jq
```

### Criar sala e executar seu estado aceito

```sh
ROOM=$(curl --fail-with-body -sS -X POST "$API/api/rooms")
ROOM_ID=$(printf '%s\n' "$ROOM" | jq -er '.roomId')
ACCESS_CODE=$(printf '%s\n' "$ROOM" | jq -er '.accessCode')
MEMBER=$(jq -n --arg code "$ACCESS_CODE" '{accessCode:$code, name:"Ana"}' |
  curl --fail-with-body -sS "$API/api/rooms/join" \
    -H 'Content-Type: application/json' --data-binary @-)
TOKEN=$(printf '%s\n' "$MEMBER" | jq -er '.resumeToken')

INPUTS=$(curl --fail-with-body -sS "$API/api/rooms/$ROOM_ID/inputs" \
  -H "Authorization: Bearer $TOKEN")
REVISION=$(printf '%s\n' "$INPUTS" | jq -er '.revision')
jq -n --argjson revision "$REVISION" '{revision:$revision, inputs:["5"]}' |
  curl --fail-with-body -sS -X PUT "$API/api/rooms/$ROOM_ID/inputs" \
    -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
    --data-binary @- | jq

# Opcional: entre pelo código na interface e edite o documento via Yjs.
# Sem editor conectado, o código continua vazio; executá-lo é válido.
STATE=$(curl --fail-with-body -sS "$API/api/rooms/$ROOM_ID" \
  -H "Authorization: Bearer $TOKEN")
INPUTS=$(curl --fail-with-body -sS "$API/api/rooms/$ROOM_ID/inputs" \
  -H "Authorization: Bearer $TOKEN")
RUN=$(jq -n --argjson state "$STATE" --argjson inputs "$INPUTS" \
  '{expectedSource:$state.source, inputsRevision:$inputs.revision}' |
  curl --fail-with-body -sS "$API/api/rooms/$ROOM_ID/executions" \
    -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
    --data-binary @-)
RUN_ID=$(printf '%s\n' "$RUN" | jq -er '.id')
curl --fail-with-body -sS "$API/api/rooms/$ROOM_ID/executions" \
  -H "Authorization: Bearer $TOKEN" | jq
curl --fail-with-body -sS "$API/api/rooms/$ROOM_ID/executions/$RUN_ID" \
  -H "Authorization: Bearer $TOKEN" | jq
curl --fail-with-body -sS -X POST "$API/api/rooms/$ROOM_ID/executions/$RUN_ID/cancel" \
  -H "Authorization: Bearer $TOKEN" | jq
```

Se código/entradas mudarem entre a consulta e o início, `409` exige recarregar
e tentar novamente. Consulte status até `finished` para tratar o resultado
como final. Programa curto pode terminar antes do cancelamento, que continua
idempotente. `curl` verifica HTTP; edição/convergência CRDT exige clientes Yjs
ou a interface. Texto enviado pelo cliente não substitui o documento Go.

## Persistência, migrações e backup

Programas, desafios/casos, tentativas/snapshots/resultados e pareceres usam
o mesmo SQLite e pool. Há no máximo uma conexão aberta/ociosa;
`busy_timeout=5000` e `foreign_keys=ON` são reaplicados pelo DSN `_pragma` a cada
conexão nova. Caminhos comuns são codificados como URLs, preservando espaços e
caracteres especiais; banco em arquivo usa WAL.

As [migrações 001 a 004](internal/database/migrations/) são embutidas com
`go:embed`, aplicadas numa transação e registradas em `schema_migrations`.
Reabrir aplica somente pendentes, sem depender do diretório de execução.
Evoluções exigem novas migrações; não edite as já aplicadas.

Na inicialização, `running` torna-se `interrupted` com `server_restarted`:
resultados gravados são preservados, os demais ficam `not_run`, sem reexecução.
Isso pressupõe **uma única instância da API por banco**, para não interromper
avaliações de outro processo. Consultas completas de desafios/tentativas usam
transação para não combinar versões. Horários de atualização são obtidos após
adquirir a transação serializada; isso não garante monotonicidade se o relógio
do sistema retroceder.

Salas, documentos, participantes, entradas e resultados compartilhados ficam
somente em memória. Retém-se execução atual ou última por sala; iniciar outra
torna o ID anterior indisponível. Sala sem conexões expira em 15 minutos;
participação desconectada pode ser retomada por cinco minutos. Sair não encerra
a sala e o criador não possui papel especial. Expiração/reinício elimina salas
e resultados; não há histórico persistente.

Para backup, pare a única instância e aguarde sua saída. O fechamento normal
da última conexão normalmente faz checkpoint do WAL. **Não copie somente o
`.db` ativo**: dados confirmados podem estar no `-wal`. Se restarem auxiliares
após a parada, conserve o conjunto `.db`, `-wal`, `-shm` consistentemente, ou
faça checkpoint/backup SQLite apropriado antes de guardar só o principal.
Restaure com o servidor parado, sem misturar auxiliares de outro banco. Use
o caminho de `-db`. Os padrões da raiz ignoram `.db`/`.sqlite` e seus `-wal`,
`-shm`, `-journal` em `backend/data/`; outros locais exigem cuidado equivalente.

## Cotas e limitações conhecidas

Strings são medidas em bytes UTF-8 **após decodificar JSON**; corpo HTTP pelos
bytes recebidos, incluindo sintaxe, escapes e campos. As cotas são simultâneas:
respeitar fonte/entradas não dispensa a do corpo. Nomes/títulos usam caracteres Unicode.

| Recurso | Limite |
| --- | ---: |
| `source`, `initialSource`, `expectedSource` | 65.536 bytes cada |
| Entradas por execução/programa/caso/sala | 256 itens; 4.096 bytes/item; 65.536 bytes somados |
| Corpo: execução individual, programas, submissão de tentativa, entradas/início de execução da sala | 131.072 bytes |
| Corpo: desafios, inclusive alteração de status | 524.288 bytes |
| Corpo: parecer | 65.536 bytes |
| Corpo: entrada na sala | 4.096 bytes |
| Descrição do desafio | 16.384 bytes |
| Casos por desafio | 1 a 20; quantidade inválida retorna `400 invalid_test_cases` |
| `expectedOutput` por caso | 65.536 bytes |
| Comentário do parecer | 8.192 bytes |
| Saída por execução/caso | 65.536 bytes |
| Eventos por execução/caso | 2.048 itens; 262.144 bytes somados de JSON individual |
| Prazo individual, da sala e por caso | 2 segundos, cooperativo |
| Prazo total da avaliação de tentativa | 10 segundos, cooperativo |
| Contexto de limpeza por gravação de tentativa | Até 5 segundos |

`inputs` é opcional na execução individual/programas; obrigatório nos casos e
no PUT da sala. Saída/eventos que ultrapassariam a cota são recusados integralmente;
se preencherem exatamente, são aceitos e interrompem naquele callback. O JSON
dos eventos não conta colchetes/vírgulas do array. Pode faltar evento terminal
ou evento `output` da última saída aceita.

Precedência de classificação: limite de saída, limite de eventos, cancelamento,
entrada esgotada, demais falhas do host. `cancelled` pode coexistir com erro de
cota; causas Go são preservadas. O avaliador distingue cota do caso de interrupção geral.

O prazo começa antes da análise, mas **Lex, Parse e Analyze não consultam o
contexto**. Análise inválida pode terminar após o prazo e ainda retornar `200`
com diagnósticos na execução individual; código aprovado alcança a execução
com contexto expirado. A interpretação coopera nos comandos, avaliações e
callbacks. Não há teto rígido de CPU para toda entrada ou isolamento por processo;
análise pode atrasar o encerramento.

| Recurso colaborativo | Limite |
| --- | ---: |
| Salas | 8 |
| Participações conectadas + desconectadas por sala | 8 |
| Conexões globais, incluindo substituídas ainda encerrando | 16 |
| Execuções compartilhadas ativas | 1/sala; 8 globais, incluindo expiradas ainda terminando |
| Estado CRDT completo codificado em Yjs V1 | 64 KiB (65.536 bytes) |
| Mensagem recebida/enviada, com envelope y-websocket | 256 KiB (262.144 bytes) |
| Fila de envio por conexão | 16 mensagens |
| Taxa por conexão | 100 mensagens/s, burst 200 |

A cota cumulativa de **2 MiB de updates foi removida**; não há orçamento de
tráfego acumulado. Estado é validado numa candidata antes da publicação, incluindo
envelope de ressincronização. Excesso preserva o documento aceito. Cliente lento
é desconectado quando sua fila enche. A interface interrompe reenvio da réplica
recusada, preserva texto para cópia e exige recarga explícita numa réplica nova;
veja [recuperação](docs/rooms.md#recuperação-de-uma-alteração-recusada).

64 KiB mede estado CRDT, com metadados/tombstones, não texto visível, heap ou
tráfego. Não há garantia de memória, CPU ou duração ilimitadas. Cotas de awareness,
pendências e prazos de transporte: [docs/rooms.md](docs/rooms.md#limites-e-ciclo-de-vida).

Não há autenticação/autorização, persistência/histórico de salas ou histórico
de pareceres. Não há controle global de concorrência para `/api/execute` e
submissões de tentativas; as oito vagas são específicas das salas. Frontend
definitivo e identificação de usuários continuam fora desta entrega.

## Testes

Em `backend/`, com bancos temporários dos testes:

```sh
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
gofmt -l cmd internal
```

Integração da fachada/interpretador, na raiz:

```sh
(cd caminho && go test -count=1 ./...)
(cd caminho && go vet ./...)
git diff --check
```

`git diff --check` não cobre arquivos não rastreados: confira-os diretamente
antes do stage. Race e scripts que compilam com `-race` exigem plataforma/toolchain
com suporte a race e CGO (normalmente compilador C disponível); o servidor
normal continua usando SQLite sem CGO.

Em `frontend/`, após instalação frozen:

```sh
bun test
bun run build
bun run test:rooms           # cmd/api: Go -race, banco/porta temporários, Yjs real
bun run test:collab          # harness original, mesmo núcleo/transporte
bun run test:collab:browser  # Firefox, cmd/api e Vite já iniciados
```

Os scripts de protocolo iniciam/encerram suas próprias instâncias, sem usar
`backend/data/caminho.db`. Verificam convergência com Go, Unicode, exclusões,
edição offline, reconexão e ausência de orçamento cumulativo. O gerenciado
acrescenta participação, cotas/recuperação e execução comum.

O harness antigo permanece: ainda cobre saturação de salas/conexões e
encerramento com múltiplos WebSockets reais, não integralmente substituídos
pelos testes gerenciados. Não há dois protocolos independentes.

O teste de navegador requer `firefox` no PATH com WebDriver BiDi. Usa perfil
temporário headless e dois contextos isolados, sem Selenium/Playwright.
Inicie antes API com banco temporário em `127.0.0.1:8080` e Vite em
`127.0.0.1:5173`, conforme acima. Ele usa a interface real e pode criar salas
na instância indicada; não substitui os testes de protocolo. Para validação
manual, abra janela normal e privativa e siga o
[roteiro de duas sessões](docs/rooms.md#uso-e-validação).
