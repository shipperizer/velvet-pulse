# AI Agent Execution System (AGENTS.md)

This file governs behavioral execution, architecture, and code conventions for all agents operating on this repository.

---

## 1. Project Overview & Architecture

### Project Overview
This is a Go public API service for E2B sandboxes. It handles OAuth2/OIDC authentication (via Ory Hydra RS256 JWTs), project-based multi-tenancy, rate limiting/quotas (via Redis), and sandbox lifecycle management (via PostgreSQL + `sqlc`).

### Target Package Layout
- **cmd/**: Application entrypoint, configuration loading, dependency injection, and graceful shutdown
- **internal/domain/**: Pure domain models, errors, and repository/service interfaces (no DB or HTTP transport types)
- **internal/auth/**: OAuth2 client flow (Ory Hydra) and JWKS RS256 JWT validation middleware
- **internal/storage/postgres/**: `sqlc`-generated queries, migrations, and repository implementations
- **internal/ratelimit/**: Redis-backed rate limiting and quota enforcement
- **internal/http/**: `chi/v5` router, handlers, request/response DTOs, and middleware

### Interface-Driven Design
- Define interfaces at the consumer or domain boundary (`interfaces.go`).
- Concrete implementations live in `internal/`.
- Generate mocks via `go:generate` using `go.uber.org/mock/mockgen`; do not commit generated mocks unless required.

---

## 2. Technical Stack Context

```json
{
  "runtime": {
    "language": "Go",
    "version": "1.24+",
    "compiler_flags": ["-race"]
  },
  "frameworks": {
    "router": "chi/v5",
    "database_driver": "jackc/pgx/v5",
    "sql_codegen": "sqlc",
    "cache_ratelimit": "redis/go-redis/v9",
    "testing": "standard-library-testing",
    "integration_testing": "testcontainers-go"
  },
  "linting": {
    "engine": "golangci-lint",
    "linters": ["govet", "staticcheck", "errcheck", "gosec", "revive"]
  }
}
```

---

## 3. Strict Code-Generation Protocols

### Non-Negotiable Anti-Patterns
1. **No Naked Contexts**: Never pass `context.Background()` or `context.TODO()` past `cmd/` or HTTP handler entrypoints.
2. **No `init()` Functions**: Use explicit, dependency-injected initialization functions that return errors.
3. **No Global State**: Inject loggers, DB pools, Redis clients, and config explicitly through constructors.
4. **No Unbounded Network Calls**: Every DB query, Redis call, and HTTP call (e.g., Hydra JWKS/token) MUST have a context timeout.
5. **No Abrupt Terminations**: Intercept `SIGTERM`/`SIGINT` and drain in-flight HTTP requests and DB/Redis pools gracefully.
6. **No External Test Assertions**: Use ONLY the standard library `testing` package (`if`, `t.Errorf`, `t.Fatalf`). Do NOT use `testify/assert` or `testify/require`.
7. **All Postgres Access via `sqlc`**: Never write raw ad-hoc SQL strings in Go application code; all queries go through `sqlc`-generated code.

---

## 4. Code & Architecture Conventions

### Error Handling
- Start error messages with lowercase verbs: `"cannot ..."`, `"failed to ..."`, `"invalid ..."`.
- Use `%w` only when callers must inspect the error; use `%v` otherwise.
- Log errors only at the application edge (HTTP handlers / `cmd/`), never in intermediate layers when returning the error.

### Naming & Structure
- Always name receivers consistently (e.g., `func (s *Service) Create(...)`).
- Add concise doc comments on all exported functions and types starting with the symbol name.
- Use early returns to avoid deep nesting.

### Documentation
- On every code update, update `README.md` to reflect any changed endpoints, configuration, or bootstrap/deployment steps.

### Testing
- Use table-driven tests for unit tests.
- Integration tests MUST use `testcontainers-go` (with `DOCKER_HOST` pointing to Podman socket when running locally) and guard on `testing.Short()` so `go test -short ./...` runs unit tests fast.
- Container-start failure in integration tests is fatal (`t.Fatalf`), never skipped.
