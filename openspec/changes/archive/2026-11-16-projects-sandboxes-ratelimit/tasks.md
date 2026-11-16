# Tasks

## 1. Domain Models, Config & PostgreSQL `sqlc` Layer

- [x] 1.1 Add `DATABASE_URL` and rate-limit settings to `internal/config/config.go` and verify `go test -short ./internal/config/...` passes
- [x] 1.2 Create domain models and repository interfaces in `internal/domain/` and verify `go build ./internal/domain/...` succeeds
- [x] 1.3 Add SQL migrations, `sqlc.yaml`, and queries in `internal/storage/postgres/` and run `sqlc generate`
- [x] 1.4 Implement PostgreSQL repository in `internal/storage/postgres/` and verify `testcontainers-go` tests pass

## 2. Redis Membership Cache & 2-Bucket Rate Limiter

- [x] 2.1 Implement Redis project membership cache in `internal/auth/membership.go` and verify unit tests pass
- [x] 2.2 Implement 2-bucket sliding-window rate limiter and middleware in `internal/ratelimit/` and verify unit tests pass

## 3. Lazy User Provisioning, Project & Sandbox HTTP Handlers

- [x] 3.1 Add lazy user provisioning middleware and context helpers in `internal/auth/` and verify unit tests pass
- [x] 3.2 Implement project and sandbox handlers in `internal/http/` and wire `/v1` routes in `internal/http/router.go`
- [x] 3.3 Add table-driven unit tests for project and sandbox handlers in `internal/http/` and verify `make test-short` passes

## 4. Server Wiring, Compose/K8s Config & End-to-End Verification

- [x] 4.1 Wire PostgreSQL pool, migrations, membership cache, rate limiter, and `/status` in `cmd/api/main.go` and `docker-compose.yml` / `k8s/`
- [x] 4.2 Add end-to-end integration tests with PostgreSQL and Redis containers and update `README.md` and verify `make test` passes
