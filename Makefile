SHELL := /bin/bash
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.DEFAULT_GOAL := help

.PHONY: help
help: ## Lista os alvos disponíveis
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

.PHONY: web
web: ## Compila o painel (web/dist), que é embutido no binário
	cd web && npm install --silent && npm run build

.PHONY: build
build: ## Compila os binários em ./bin (use `make all` para incluir o painel)
	go build -ldflags "$(LDFLAGS)" -o bin/cyberlabd ./cmd/cyberlabd
	go build -ldflags "$(LDFLAGS)" -o bin/cyberlab ./cmd/cyberlab

.PHONY: all
all: web build ## Painel e binários, na ordem certa

.PHONY: run
run: ## Sobe o cyberlabd localmente
	go run -ldflags "$(LDFLAGS)" ./cmd/cyberlabd

.PHONY: test
test: ## Roda os testes
	go test ./... -count=1

.PHONY: cover
cover: ## Roda os testes com relatório de cobertura
	go test ./... -count=1 -coverprofile=coverage.out
	go tool cover -func=coverage.out | tail -1

.PHONY: check
check: ## Formatação, vet e testes — o que deve passar antes de commitar
	@test -z "$$(gofmt -l . | grep -v '^web/')" || { echo "arquivos fora do gofmt:"; gofmt -l . | grep -v '^web/'; exit 1; }
	go vet ./...
	go test ./... -count=1

.PHONY: verify
verify: ## Verificação completa: compila, testa e sobe um lab real no Docker
	./scripts/verify.sh all

.PHONY: verify-build
verify-build: ## Só compilação, vet e testes
	./scripts/verify.sh build

.PHONY: verify-e2e
verify-e2e: ## Só o teste ponta a ponta contra o Docker
	./scripts/verify.sh e2e

.PHONY: tidy
tidy: ## Reorganiza as dependências
	go mod tidy

.PHONY: health
health: ## Consulta o healthcheck da instância local
	@curl -sS http://127.0.0.1:8080/healthz | python3 -m json.tool

.PHONY: clean
clean: ## Remove binários e artefatos de teste
	rm -rf bin coverage.out
