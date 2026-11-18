# Tasks

## 1. Database Schema and Repository Pagination (UUIDv7)

- [x] 1.1 Update `internal/storage/postgres/migrations/003_projects_pagination_idx.sql` to create `idx_projects_id_desc` on `projects (id DESC)` and verify with `sqlc vet`.
- [x] 1.2 Update `CreateProject` and `ListProjectsByUser` in `internal/storage/postgres/queries/queries.sql` for UUIDv7 IDs and `p.id < cursor_id ORDER BY p.id DESC` and run `sqlc generate`.
- [x] 1.3 Remove `ProjectCursor` from `internal/domain/models.go`, update `ProjectRepository.ListProjectsByUser` in `internal/domain/interfaces.go` and `internal/storage/postgres/repository.go` to use `*uuid.UUID` and `uuid.NewV7()`, and verify `go build ./...`.
- [x] 1.4 Update pagination tests in `internal/storage/postgres/repository_test.go` for UUIDv7 keyset ordering and verify `go test -v ./internal/storage/postgres/...` passes.

## 2. HTTP Handlers (`limit + 1` and UUID Cursor)

- [x] 2.1 Update `ProjectHandler.List` in `internal/http/projects.go` to parse UUID `cursor`, keep `limit + 1` lookahead, and emit UUID `next_cursor`.
- [x] 2.2 Update `SandboxHandler.List` in `internal/http/sandboxes.go` to use `limit + 1` lookahead and verify unit tests pass.
- [x] 2.3 Update handler unit tests in `internal/http/handlers_test.go`, `internal/auth/membership_test.go`, and `internal/http/plans_test.go` for UUID cursor pagination and run `go test -race -short ./...`.

## 3. Config (`envconfig`) and Zap JSON `LOG_LEVEL`

- [x] 3.1 Add `github.com/kelseyhightower/envconfig` and refactor `internal/config/config.go` (plus `LogLevel` with default `info`) and update `internal/config/` tests.
- [x] 3.2 Update `cmd/api/main.go` to configure `zap.NewProductionConfig()` JSON logging with `cfg.LogLevel` and verify `go build ./...`.

## 4. Documentation and End-to-End Verification

- [x] 4.1 Update `API.md`, `README.md`, and `docs/sqlc.md` for UUIDv7 project cursor pagination and `LOG_LEVEL` config.
- [x] 4.2 Run `make test` (`go test -race -coverprofile=coverage.out ./...`) and `./scripts/smoke-e2e.sh` to verify all checks pass.
