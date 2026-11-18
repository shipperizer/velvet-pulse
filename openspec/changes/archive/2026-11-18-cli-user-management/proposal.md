# Proposal

## Why

The service provisions users lazily during `/v1/*` requests, but local development and testing still depend on the Hydra demo login UI. The demo UI accepts only `foo@bar.com`. A command-line interface can create users directly and can test user-scoped flows without the browser.

## What Changes

- Add a Cobra-based CLI entrypoint in `cmd/cli/`.
- Add `user create`, `user list`, and `user delete` commands that manage `users` rows through the domain repository.
- Add a development-only `token issue` command that mints a signed JWT for a given subject so tests can exercise authenticated routes.
- Keep production token issuance in Ory Hydra. The CLI token command is for local and integration testing only.
- Update `README.md` and scripts to use the CLI where helpful.

## Capabilities

### New Capabilities
- `cli-user-management`: Cobra commands for creating, listing, and deleting users, plus a development-only token issuance command.

### Modified Capabilities
- `user-auth`: Clarify that user rows are provisioned lazily on first `/v1/*` request, not at OAuth callback.

## Impact

- **Code**: New package under `cmd/cli/` and shared auth/token helpers.
- **Database**: Uses existing `users` table.
- **Dependencies**: Adds `github.com/spf13/cobra`.
- **Security**: Token issuance command must be disabled or clearly marked as development-only.
