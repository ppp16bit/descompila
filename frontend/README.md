# Caminho — base do frontend

React 19, TypeScript 5.9, Vite 6 e Bun 1.4.4. Página inicial mínima, com os
módulos de integração preservados para construir a interface definitiva.

```sh
bun install --frozen-lockfile
bun run dev
bun test
bun run build
bun run preview
```

Inicie `go run ./cmd/api` em `../backend` em outro terminal. O proxy `/api`
aponta para `127.0.0.1:8080` e suporta WebSocket.

## Estrutura preservada

- `src/api.ts`, `execution.ts`, `events.ts`: contratos, limites e explicações.
- `src/room-client.ts`: HTTP, participação, Yjs, reconexão e recuperação.
- `src/room-execution-client.ts`: revisões, conflitos e seleção de resultados.
- `src/room-execution.tsx`: componente reutilizável ainda não montado, com
  polling, entradas, snapshot e cancelamento da execução compartilhada.
- `tests/`: testes dos contratos e clientes.
- `proof-tests/interoperability.ts`: regressão de protocolo com Yjs real.

`bun run test:rooms` inicia cmd/api com banco temporário; `bun run test:collab`
testa o harness antigo. Exigem Go e suporte ao race detector. Preservam
convergência, Unicode, limites, reconexão e execução compartilhada.

Foram retiradas as telas provisórias e seu teste de navegador. CodeMirror e
seu binding foram removidos por não haver editor montado. Yjs e y-websocket
continuam nas versões validadas. Não há design definitivo ou novos fluxos.

## Documentação do backend pendente

`backend/README.md`, `backend/docs/rooms.md` e `backend/docs/collab-proof.md`
ainda referenciam `/collab-proof.html`, a tela individual e
`bun run test:collab:browser`, removidos nesta etapa. Ajustar essas referências
posteriormente. Os testes de protocolo continuam disponíveis.

Não versionar node_modules, dist, caches ou bancos.
