# Tasks

## 1. Configuration

- [x] 1.1 Add config fields for rate limits and plan quotas and verify `go test -short ./internal/config/...`

## 2. Quota Enforcement

- [x] 2.1 Update `PlanMaxRunningSandboxes` usage to accept configured limits and verify `go test -short ./internal/storage/postgres/...`

## 3. Documentation

- [x] 3.1 Document new environment variables in `README.md` and verify `go build ./...`
