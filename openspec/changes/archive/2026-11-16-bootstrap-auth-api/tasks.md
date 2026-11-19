# Tasks

## 1. Go Module & Configuration Bootstrap

- [x] 1.1 Initialize `go.mod` with `chi/v5`, `oauth2`, `jwx/v2`, `go-redis/v9`, and `client_golang`, and verify `go mod tidy` succeeds
- [x] 1.2 Create `internal/config/config.go` for environment config loading and verify unit tests pass with `go test -short ./internal/config/...`

## 2. Observability Endpoints (`/status` and `/metrics`)

- [x] 2.1 Implement `GET /status` and `GET /metrics` in `internal/http/` with an isolated Prometheus registry and verify `go build ./...` succeeds
- [x] 2.2 Add table-driven unit tests for `/status` and `/metrics` in `internal/http/` and verify `go test -short ./internal/http/...` passes

## 3. OAuth2 State Store & Login/Callback Handlers

- [x] 3.1 Define `StateStore` and `TokenExchanger` interfaces in `internal/auth/interfaces.go` and implement Redis `StateStore` in `internal/auth/state.go`
- [x] 3.2 Implement `GET /auth/login` and `GET /auth/callback` in `internal/auth/oauth.go` and verify table-driven unit tests pass

## 4. JWKS RS256 Bearer Middleware & Protected Route

- [x] 4.1 Implement `JWKSValidator` and Bearer auth middleware in `internal/auth/middleware.go` with `GET /auth/me` handler
- [x] 4.2 Add table-driven unit tests for valid, expired, wrong-alg, and missing tokens in `internal/auth/middleware_test.go`

## 5. Server Wiring & End-to-End Integration Verification

- [x] 5.1 Wire routes and graceful `SIGINT`/`SIGTERM` shutdown in `cmd/api/main.go` and verify `make build` produces `bin/sandbox-api`
- [x] 5.2 Add `testcontainers-go` integration tests for Redis state and auth flow and verify `make test` and `README.md` docs
