# Tasks

## 1. Version Package and HTTP Endpoint

- [x] 1.1 Create `internal/version/const.go` with `Version` constant and verify `go build ./...`
- [x] 1.2 Add `VersionHandler` in `internal/http/observability.go`, register `GET /version` in `internal/http/router.go`, and verify `go test -short ./internal/http/...`
- [x] 1.3 Document `GET /version` in `README.md` and verify `go build ./cmd/api/...`
