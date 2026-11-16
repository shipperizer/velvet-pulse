# Proposal

## Why

The API runs database migrations on startup, uses default logging, and lacks per-endpoint latency metrics. These gaps complicate safe deployments and observability.

## What Changes

- Make graceful shutdown handle SIGTERM and SIGINT and drain in-flight requests.
- Move database migrations to a separate CLI command instead of running them on API startup.
- Replace standard logging with zap structured logging.
- Add HTTP middleware that records request duration histograms labeled by method, route, and status code.
- Update Docker Compose and Kubernetes manifests for the new command and configuration.
- Verify the full stack locally.

## Capabilities

### New Capabilities
- `database-migrations`: Separate migration command for PostgreSQL schema updates.

### Modified Capabilities
- `service-observability`: Add per-endpoint request duration histograms.

## Impact

- **Code**: `cmd/api`, `cmd/migrate`, `internal/http`, logging setup.
- **Dependencies**: Add `go.uber.org/zap` and Prometheus histogram support.
- **Deployment**: New migration job/step before API rollout.
