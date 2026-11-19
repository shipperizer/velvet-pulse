XDG_RUNTIME_DIR ?= /run/user/$(shell id -u)
export DOCKER_HOST ?= unix://$(XDG_RUNTIME_DIR)/podman/podman.sock

COMPOSE ?= docker compose

.PHONY: help up down logs ps build run test test-short lint sqlc govulncheck

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-15s %s\n", $$1, $$2}'

up: ## Start Postgres, Redis, Ory Hydra, and API stack
	$(COMPOSE) up -d --build

down: ## Stop the compose stack
	$(COMPOSE) down

logs: ## Tail compose logs
	$(COMPOSE) logs -f

ps: ## Show compose service status
	$(COMPOSE) ps

build: ## Build the Go API server and CLI binaries
	go build -o bin/sandbox-api ./cmd/api
	go build -o bin/sandbox-cli ./cmd/cli

run: ## Run the Go API server
	go run ./cmd/api

test: ## Run all tests (unit + integration) with coverage
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -n 1

test-short: ## Run unit tests only (skip container tests) with coverage
	go test -race -short -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -n 1

lint: ## Run golangci-lint
	golangci-lint run ./...

sqlc: ## Generate sqlc database code
	sqlc generate

govulncheck: ## Run Go vulnerability check
	go install golang.org/x/vuln/cmd/govulncheck@latest
	PATH="$$(go env GOPATH)/bin:$$PATH" govulncheck ./...
