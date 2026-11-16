# Design

## Context

See `proposal.md`. The API currently migrates on startup and uses default logging.

## Goals / Non-Goals

**Goals:**
- Separate migrations from API startup.
- Add structured logging and request metrics.
- Keep graceful shutdown behavior.

**Non-Goals:**
- Changing business logic.

## Decisions

### 1. Migration Command
- **Decision**: Add `cmd/migrate` that runs embedded SQL migrations.
- **Rationale**: Allows migration jobs in Kubernetes before rollout.

### 2. Logging
- **Decision**: Use zap with JSON output.
- **Rationale**: Structured logs for observability.

### 3. Metrics Middleware
- **Decision**: Use Prometheus histogram middleware labeled by method, route, status.
- **Rationale**: Matches secure-token-service pattern.

## Risks / Trade-offs

- **[Risk] Migration command not run** -> **Mitigation**: Document in deployment steps.
