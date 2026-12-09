# Como executar o Descompila

[Projeto](README_PT-BR.md) · [English](README_RUN.md)

Clone o repositório e execute os comandos a partir da raiz.

```sh
git clone https://github.com/ppp16bit/descompila.git
cd descompila
```

## Plataforma local com Docker

Use Docker Engine com Compose v2 no Linux ou Docker Desktop com contêineres Linux no macOS e Windows. Na primeira execução, o Compose baixa do Docker Hub as imagens publicadas da API e da interface web.

```sh
docker compose up -d --wait
```

Abra o [Descompila](http://127.0.0.1:5173). Apenas a interface web é publicada em loopback. O SQLite guarda os dados no volume nomeado do projeto local. Para encerrar e preservar os dados, execute

```sh
docker compose down
```

## Desenvolvimento com Make

Instale Git, GNU Make, Bash 4.3 ou superior, Go (os módulos solicitam o toolchain 1.27.4), Bun 1.4.4 e Node.js 20.19 ou superior. Clone em um caminho sem espaços.

- **Linux:** execute `make dev`.
- **macOS:** instale GNU Make e uma versão atual do Bash com `brew install make bash`. Depois execute `gmake SHELL="$(brew --prefix bash)/bin/bash" dev`.
- **Windows:** instale o [WSL 2](https://learn.microsoft.com/pt-br/windows/wsl/install), instale as ferramentas Linux dentro da distribuição, clone o projeto nela e execute `make dev`.

Abra a [plataforma](http://127.0.0.1:5173) e encerre os servidores com Ctrl+C. Make e Docker local usam a mesma porta web por padrão. Use um por vez ou ajuste `CAMINHO_FRONTEND_PORT` no `.env` da raiz. Para apenas compilar, use o mesmo comando Make com `build` no lugar de `dev`.
