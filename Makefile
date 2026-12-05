SHELL := /bin/bash
.DEFAULT_GOAL := build

ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST))))
BACKEND := $(ROOT)/backend
FRONTEND := $(ROOT)/frontend
API := $(ROOT)/bin/caminho-api
FRONTEND_DEPS_STAMP := $(FRONTEND)/node_modules/.dependencies-installed

GO ?= go
BUN ?= bun
NODE ?= node
DB ?= $(BACKEND)/data/caminho.db

API_PORT_OVERRIDE := $(or $(CAMINHO_API_PORT),$(API_PORT))
FRONTEND_PORT_OVERRIDE := $(or $(CAMINHO_FRONTEND_PORT),$(FRONTEND_PORT))
-include $(ROOT)/.env
DEV_API_PORT := $(or $(API_PORT_OVERRIDE),$(CAMINHO_API_PORT),$(API_PORT),8080)
DEV_FRONTEND_PORT := $(or $(FRONTEND_PORT_OVERRIDE),$(CAMINHO_FRONTEND_PORT),$(FRONTEND_PORT),5173)

.PHONY: build build-backend build-frontend frontend-deps dev

build: build-backend build-frontend

build-backend:
	mkdir -p "$(dir $(API))"
	cd "$(BACKEND)" && $(GO) build -o "$(API)" ./cmd/api

frontend-deps: $(FRONTEND_DEPS_STAMP)

$(FRONTEND_DEPS_STAMP): $(FRONTEND)/package.json $(FRONTEND)/bun.lock
	cd "$(FRONTEND)" && $(BUN) install --frozen-lockfile
	touch "$@"

build-frontend: frontend-deps
	cd "$(FRONTEND)" && $(BUN) run build

dev: build-backend frontend-deps
	@set -eu; \
		cleanup() { \
			if [[ -n "$${frontend_pid:-}" ]]; then kill "$$frontend_pid" 2>/dev/null || true; fi; \
			if [[ -n "$${api_pid:-}" ]]; then kill "$$api_pid" 2>/dev/null || true; fi; \
			wait || true; \
		}; \
		trap cleanup EXIT; \
		trap 'exit 130' INT; \
		trap 'exit 143' TERM; \
		"$(API)" -addr "127.0.0.1:$(DEV_API_PORT)" -db "$(DB)" & api_pid=$$!; \
		(cd "$(FRONTEND)" && export CAMINHO_API_TARGET="http://127.0.0.1:$(DEV_API_PORT)" && \
			exec $(NODE) node_modules/vite/bin/vite.js --host 127.0.0.1 --port "$(DEV_FRONTEND_PORT)" --strictPort) & frontend_pid=$$!; \
		wait -n "$$api_pid" "$$frontend_pid"
