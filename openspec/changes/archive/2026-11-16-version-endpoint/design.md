# Design

## Context

See `proposal.md` for motivation. The service already exposes unauthenticated `/status` and `/metrics` endpoints in `internal/http/observability.go`.

## Goals / Non-Goals

**Goals:**
- Provide a single version constant in `internal/version/const.go` updated automatically by `release-please`.
- Serve `GET /version` without authentication or database/Redis dependencies.

**Non-Goals:**
- Exposing build timestamps or environment variables in `/version`.

## Decisions

### 1. Version Constant Package
- **Decision**: Define `const Version = "0.1.0" // x-release-please-version` in `internal/version/const.go`.
- **Rationale**: Matches `release-please` `extra-files` convention so automated release PRs bump the version in one place.

### 2. Handler Registration
- **Decision**: Register `GET /version` on the root router in `internal/http/router.go` alongside `/status` and `/metrics`.
- **Rationale**: Keeps observability endpoints unauthenticated and decoupled from `/v1` middleware.
