# Prova de interoperabilidade — edição simultânea

Atualização: a página agora usa as salas de `cmd/api`, documentadas em
[rooms.md](rooms.md). O harness `cmd/collab-proof` continua disponível para a
regressão original e reutiliza Document e transporte centrais. Para testar a
página e o script Firefox, inicie `go run ./cmd/api` (porta 8080), não o harness
da porta 8081. As regras atuais de participação e limites estão em rooms.md.

Este documento registra a prova original e descreve o harness que permanece
como regressão. Os resultados abaixo são registros daquela validação, não uma
declaração de execução dos testes a cada alteração documental. A API principal
já tem participantes, entradas e execução compartilhada; consulte
[rooms.md](rooms.md) para esses contratos atuais.

## Versões fixadas

| Componente | Versão |
| --- | --- |
| Go do projeto | 1.24.4 (inalterado) |
| github.com/reearth/ygo | v1.54.0 (requer Go 1.23) |
| Yjs | 13.6.30 |
| y-websocket | 2.1.0 |
| y-codemirror.next | 0.3.5 |
| @codemirror/state | 6.7.6 |
| @codemirror/view | 6.43.15 |
| codemirror | 6.0.2 |
| Bun usado | 1.4.4 |
| Firefox usado | 153.4.0esr, headless, WebDriver BiDi |

As versões diretas estão fixadas em go.mod/package.json; as transitivas constam
de go.sum/bun.lock. CodeMirror state/view foram alinhados com os requisitos das
dependências transitivas para evitar cópias distintas do estado do editor.

Fontes oficiais consultadas antes da integração:

- [ygo, versão utilizada](https://github.com/reearth/ygo/tree/v1.54.0)
- [contratos do servidor Go](https://github.com/reearth/ygo/blob/v1.54.0/provider/websocket/server.go)
- [hook de atualizações](https://github.com/reearth/ygo/blob/v1.54.0/provider/websocket/peer_update.go)
- [provider y-websocket 2.1.0](https://github.com/yjs/y-websocket/tree/v2.1.0)
- [binding CodeMirror estável](https://github.com/yjs/y-codemirror.next/tree/v0.3.5)

## Arquitetura e transporte

`cmd/collab-proof` é um processo Go separado, local, sem acesso ao SQLite.
Ele serve somente as rotas de regressão abaixo, não a interface. A execução
individual fica em `/` e a interface de salas em `/collab-proof.html`, ambas
servidas pelo Vite e usando `cmd/api`.

O provider usa framing y-websocket (tag + payload), sync e awareness de
y-protocols e updates V1. Não usa multiplexação/framing Hocuspocus.
`disableBc: true` desabilita BroadcastChannel em navegador e testes: não há
atalho de comunicação entre abas.

Cada sala tem um documento mantido pelo Go, inicialmente vazio, com Y.Text
`source`. Nenhum navegador insere um conteúdo inicial independente. O texto é
extraído por `doc.GetText("source").ToString()`, que usa o lock de leitura da
biblioteca; não é enviado pelo cliente como comprovação do estado.

O harness reutiliza `internal/rooms.Document` e o transporte de `httpapi`.
O Document serializa o acesso ao ygo; cada update é aplicado numa candidata,
validada antes de substituir o documento aceito. Não há dependência de rollback
nem chamada de apply dentro de `Transact`. O texto é lido por APIs públicas
com locks internos.

Rotas desta instância:

- `GET /api/collab-proof/ws/{room}`: upgrade WebSocket.
- `GET /api/collab-proof/rooms/{room}`: JSON `{"source":"..."}` materializado
  em Go; 404 antes da criação da sala. Não cria documento ao consultar.

Para iniciar somente esse harness, em `backend/`:

```sh
go run ./cmd/collab-proof -addr 127.0.0.1:8081
```

Não é o alvo do proxy atual da interface. `bun run test:collab` inicia sua
própria instância em porta dinâmica, sem exigir esse processo manual.

Os identificadores aceitam de 1 a 64 letras ASCII, dígitos, `_` ou `-`.
Desconectar/reconectar mantém o mesmo Y.Doc no cliente; trocar de sala cria
outra réplica. Edits offline são mesclados ao reconectar.

## Limites e encerramento

- 8 salas; 16 conexões totais; 8 conexões por sala.
- 64 KiB para o estado CRDT completo codificado em V1.
- 256 KiB por mensagem recebida ou enviada, incluindo o envelope do protocolo.
- Sem orçamento cumulativo de bytes de updates ao longo da vida da sala.
- 16 mensagens na fila de envio de cada conexão; cliente lento é desconectado
  para ressincronizar, sem descarte arbitrário de deltas.
- 100 mensagens/s com burst 200 por conexão.
- 4.096 itens pendentes no CRDT; awareness até 16 KiB e 256 IDs por sala.
- Escritas WebSocket têm prazo de 10 segundos configurado no transporte comum.

A atualização é validada numa candidata antes de substituir o documento
compartilhado. Exceder o estado de 64 KiB fecha o peer com 4409 sem alterar o
documento aceito; mensagens excessivas fecham com 1009. A página atual usa
cmd/api e oferece cópia do texto local e recuperação explícita numa réplica
nova, sem reenvio da alteração recusada, conforme [rooms.md](rooms.md). O
harness de protocolo não possui uma interface própria de recuperação.
Remover o orçamento cumulativo não garante memória, CPU ou duração ilimitadas:
metadados e tombstones ainda podem atingir a cota de estado.

O harness retém os documentos na memória até encerrar a instância, dentro do
teto de 8 salas. Reiniciar elimina tudo; não há persistência. As salas de
cmd/api têm expiração e credenciais conforme rooms.md.
O comando só aceita IP de loopback. O transporte aceita origem ausente,
origem com o mesmo host da requisição, ou `localhost:5173`/`127.0.0.1:5173`,
com esquema HTTP/HTTPS. Não deve ser publicado na internet.

SIGINT/SIGTERM chama Shutdown do servidor colaborativo (conexões hijacked não
são encerradas por http.Server.Shutdown), que fecha peers e espera goroutines,
seguido do encerramento HTTP. O prazo de encerramento é de 5 segundos; erros
são registrados. Testes cobrem peers ativos durante esse processo.

## Rodar em duas janelas

Terminal 1, dentro de backend/:

```sh
go run ./cmd/api
```

Terminal 2, dentro de frontend/:

```sh
bun install --frozen-lockfile
bun run dev --host 127.0.0.1 --port 5173 --strictPort
```

Abra `http://127.0.0.1:5173/collab-proof.html` em uma janela normal e uma
janela privativa. Crie uma sala na primeira e entre com seu código na segunda. Edite simultaneamente,
desconecte um cliente, edite dos dois lados e reconecte. Consulte o Go pelo
botão em ambas. Para outra sala, crie outra e compartilhe o novo código. O fluxo individual
permanece em `http://127.0.0.1:5173/`.

## Testes e resultados

Dentro de frontend/:

```sh
bun run test:collab
```

Esse comando compila o harness `cmd/collab-proof` em um binário Go temporário
com `-race`, inicia uma instância
em porta dinâmica, cria clientes Yjs reais com o provider fixado, verifica
condições com timeout limitado e finaliza somente o processo que iniciou.
Todos os estados finais são comparados com o texto extraído do Go por HTTP.

Para repetir os cenários contra a API principal, incluindo participação,
recuperação após recusa e execução compartilhada:

```sh
bun run test:rooms
```

Esse segundo comando inicia `cmd/api` com banco e porta temporários. Ambos
requerem suporte a Go `-race`, inclusive CGO/toolchain C. O harness antigo
permanece porque seu teste Go `TestLimitsAndShutdownWithActiveConnections`
ainda combina saturação de salas, participantes/conexões e encerramento de
múltiplos WebSockets reais; essa matriz não foi integralmente transferida
para os testes gerenciados. Documento e transporte são compartilhados.

| Cenário WebSocket | Resultado |
| --- | --- |
| Dois clientes entram em documento vazio | Passou |
| Ambos inserem texto | Passou |
| Inserções concorrentes na mesma posição | Passou; aceita AB ou BA |
| Exclusões concorrentes sobrepostas com inserção | Passou; união das exclusões preservada |
| Acentos, Unicode composto/decomposto e emojis | Passou; comparação textual exata |
| Edição offline e reconexão com edição online simultânea | Passou |
| Três reconexões com ambos desconectados | Passou; sem perda ou duplicação |
| Isolamento entre salas | Passou |
| Clientes e texto materializado em Go iguais | Passou |

Opcional, com Firefox instalado e os dois terminais acima ativos:

```sh
bun run test:collab:browser
```

Usa perfil temporário e dois user contexts isolados pelo WebDriver BiDi
embutido no Firefox, sem Selenium/Playwright. Digita no CodeMirror real e
compara os dois editores e o Go através do proxy Vite. Passou com Firefox
153.4.0esr. A leitura da asserção exclui os rótulos dos cursores: texto DOM de
awareness não faz parte do código. Os nove cenários completos são cobertos
pelo teste de protocolo; o navegador valida digitação/editor/proxy.

Na validação original também passaram testes Go com e sem race, go vet,
testes do frontend, instalação frozen e build com TypeScript. Tamanho de
bundle deve ser aferido no build atual; o registro original não descreve os
chunks após as entregas seguintes.

## Conclusão e limites da prova

É possível continuar com reearth/ygo nessa combinação fixada. Não houve
incompatibilidade reproduzida entre Yjs e Go, race ou deadlock nos cenários
executados. Isto não é teste de carga, fuzzing ou garantia para outras versões.
O harness não possui autenticação, entradas, execução, snapshots de execução,
persistência ou expiração de salas. A API principal já implementa salas com
credenciais temporárias, expiração, entradas e execução compartilhada, sem
autenticação de usuários ou persistência de salas. O frontend definitivo
continua pendente.
Nenhuma alteração no interpretador foi necessária.
