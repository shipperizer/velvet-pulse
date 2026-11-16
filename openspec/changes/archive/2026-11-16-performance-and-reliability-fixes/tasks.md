# Tasks

## 1. Config & Database Layer Improvements

- [x] 1.1 Populate `cfg.PlanQuotas` only when `PLAN_QUOTA_*` env vars are explicitly set and verify `go test -short ./internal/config/...`
- [x] 1.2 Add `schema_migrations` tracking and advisory lock in `internal/storage/postgres/migrate.go` and read-first `UpsertUserBySub` + UUIDv7 sandbox insert in `sqlc` and verify `go test ./internal/storage/postgres/...`

## 2. Redis User Cache & HTTP Hardening

- [x] 2.1 Add Redis `sub -> user_id` caching in `internal/auth/provision.go` and verify `go test -short ./internal/auth/...`
- [x] 2.2 Normalize unmatched route labels to `"unmatched"` and enforce a 1 MB request body limit in `internal/http/` and verify `go test -short ./internal/http/...`
- [x] 2.3 Update `README.md` and verify `make test` and `make build` succeed
