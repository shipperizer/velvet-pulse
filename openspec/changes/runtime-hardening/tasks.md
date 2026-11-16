# Tasks

## 1. Graceful Shutdown

- [ ] 1.1 Verify SIGTERM/SIGINT handling drains requests and verify `go test -short ./cmd/api/...`

## 2. Migration Command

- [ ] 2.1 Add `cmd/migrate` and remove auto-migration from API startup, verify `go build ./...`

## 3. Logging

- [ ] 3.1 Replace logging with zap and verify `go build ./...`

## 4. Metrics Middleware

- [ ] 4.1 Add histogram middleware and verify `go test -short ./internal/http/...`

## 5. Deployment

- [ ] 5.1 Update Docker Compose and k8s manifests and verify `make up`
