# Run Descompila

[Project](README.md) · [Português (Brasil)](README_RUN_PT-BR.md)

Clone the repository and run the commands from its root.

```sh
git clone https://github.com/ppp16bit/descompila.git
cd descompila
```

## Local platform with Docker

Use Docker Engine with Compose v2 on Linux, or Docker Desktop with Linux containers on macOS and Windows. Compose downloads the published API and web images from Docker Hub on first use.

```sh
docker compose up -d --wait
```

Open [Descompila](http://127.0.0.1:5173). Only the web interface is published on loopback. SQLite keeps its data in the local project’s named volume. To stop the stack and keep the data, run

```sh
docker compose down
```

## Development with Make

Install Git, GNU Make, Bash 4.3 or later, Go (the modules request toolchain 1.27.4), Bun 1.4.4 and Node.js 20.19 or later. Clone into a path without spaces.

- **Linux:** run `make dev`.
- **macOS:** install GNU Make and a current Bash with `brew install make bash`, then run `gmake SHELL="$(brew --prefix bash)/bin/bash" dev`.
- **Windows:** install [WSL 2](https://learn.microsoft.com/windows/wsl/install), install the Linux development tools inside the distribution, clone there and run `make dev`.

Open [the workspace](http://127.0.0.1:5173) and stop the servers with Ctrl+C. Make and local Docker use the same default web port. Run one at a time or change `CAMINHO_FRONTEND_PORT` in the root `.env`. For a build only, use the same Make command with `build` instead of `dev`.
