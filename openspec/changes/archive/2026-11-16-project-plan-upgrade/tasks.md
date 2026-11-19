# Tasks

## 1. Database Schema and Domain Repository

- [x] 1.1 Add `internal/storage/postgres/migrations/002_plans.sql` seeding `free` and `pro` plans and verify `go build ./...`
- [x] 1.2 Add `plans` and project-plan `sqlc` queries, regenerate code, and verify `sqlc generate`
- [x] 1.3 Implement `PlanRepository` and owner-checked `UpdateProjectPlan` in `internal/storage/postgres` and verify `go test -short ./internal/storage/postgres/...`

## 2. Redis Plan Cache and Plan-Aware Rate Limiting

- [x] 2.1 Implement `RedisPlanCache` (`project:plan:<project_id>`) and unit tests and verify `go test -short ./internal/auth/...`
- [x] 2.2 Implement plan-aware project and user rate-limit middleware and tests and verify `go test -short ./internal/ratelimit/...`

## 3. HTTP Endpoints (`GET /v1/plans` and `PATCH /v1/projects/{id}/plan`)

- [x] 3.1 Implement `GET /v1/plans` and `PATCH /v1/projects/{id}/plan` handlers and unit tests and verify `go test -short ./internal/http/...`
- [x] 3.2 Document `GET /v1/plans` and `PATCH /v1/projects/{id}/plan` in `README.md` and verify `go build ./cmd/api/...`

## 4. CLI Plan Commands (`plan create` and `plan list`)

- [x] 4.1 Implement `sandbox-cli plan create` and `sandbox-cli plan list` with unit tests and verify `go test -short ./cmd/cli/...`
- [x] 4.2 Document CLI `plan` commands in `README.md` and update `scripts/loadtest-highplan.sh` and verify `bash -n scripts/*.sh`

## 5. Integration Verification

- [x] 5.1 Verify all unit and integration tests pass with `go test -race ./...`
