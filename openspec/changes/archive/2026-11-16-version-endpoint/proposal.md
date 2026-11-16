# Proposal

## Why

Operators and release automation need an unauthenticated HTTP endpoint that reports the running service version. Adding `GET /version` backed by a `release-please`-managed constant connects CI/CD releases directly to runtime observability.

## What Changes

- **In Scope**:
  - Add `internal/version/const.go` with `const Version = "0.1.0" // x-release-please-version`.
  - Expose `GET /version` returning `200 OK` and `{"version": "<version>"}`.
  - Document `GET /version` in `README.md`.
- **Out of Scope**:
  - Git commit SHA or build-date injection via linker flags.

## Capabilities

### New Capabilities

### Modified Capabilities
- `service-observability`: Add `GET /version` endpoint returning the service version as JSON.

## Impact

- **Code**: New `internal/version/const.go`, `VersionHandler` in `internal/http/observability.go`, and route registration in `internal/http/router.go`.
- **Release Automation**: `release-please-config.json` tracks `internal/version/const.go`.
