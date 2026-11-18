# Design

## Context

See `proposal.md` for motivation. The service already stores users in PostgreSQL and provisions them lazily. The API has no CLI today.

## Goals / Non-Goals

**Goals:**
- Add a Cobra-based CLI without changing HTTP behavior.
- Reuse existing domain repositories and PostgreSQL connection setup.
- Keep token issuance clearly marked as development-only.

**Non-Goals:**
- Replacing Hydra for production authentication.
- Full password management or account recovery.

## Decisions

### 1. CLI Location
- **Decision**: Add `cmd/cli/main.go` as a separate binary from the API.
- **Rationale**: Keeps operational tooling independent from the API process.

### 2. User Management Commands
- **Decision**: Use `internal/domain.UserRepository` methods directly from the CLI.
- **Rationale**: Avoids duplicating SQL or HTTP calls.

### 3. Development Token Issuance
- **Decision**: Add a `token issue` command that signs a JWT with a local development RSA key and prints it.
- **Rationale**: Allows tests to obtain a valid token without Hydra.
- **Alternative**: Use Hydra password grant. Rejected because it requires enabling less secure grants and still needs a login UI.

## Risks / Trade-offs

- **[Risk] Development token command leaks into production** -> **Mitigation**: Require an explicit `--dev` flag or environment gate.
- **[Risk] CLI and API drift** -> **Mitigation**: Share repository interfaces and config loading.

## Open Questions

- Should token issuance use a fixed development key or the application's configured JWKS private key?
