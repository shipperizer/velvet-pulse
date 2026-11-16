# Tasks

## 1. CLI Bootstrap

- [ ] 1.1 Add `github.com/spf13/cobra` to `go.mod` and verify `go build ./...`
- [ ] 1.2 Create `cmd/cli/main.go` with root command and verify `go build ./cmd/cli/...`

## 2. User Management Commands

- [ ] 2.1 Implement `user create`, `user list`, and `user delete` commands using `domain.UserRepository` and verify `go test -short ./cmd/cli/...`
- [ ] 2.2 Add table-driven tests for command argument validation and verify `go test -short ./cmd/cli/...`

## 3. Development Token Issuance

- [ ] 3.1 Implement `token issue --subject <sub>` behind a `--dev` flag and verify it prints a JWT with the requested `sub`
- [ ] 3.2 Add tests for production guard refusal and verify `go test -short ./cmd/cli/...`

## 4. Documentation

- [ ] 4.1 Update `README.md` with CLI usage examples and verify `go build ./...`
