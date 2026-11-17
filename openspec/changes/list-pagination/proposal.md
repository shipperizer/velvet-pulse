# Proposal

## Why

`GET /v1/projects` currently uses an opaque base64url `(created_at, id)` cursor because `projects.id` uses UUIDv4. Switching `projects.id` to time-ordered UUIDv7 aligns project pagination with sandbox pagination (`?cursor=<uuid>&limit=<1..100>`), eliminates composite timestamp-UUID encoding, and guarantees strict chronological ordering at any time. In addition, the service needs configurable `LOG_LEVEL` for its `zap` JSON logger and `github.com/kelseyhightower/envconfig` for declarative environment parsing.

## What Changes

- Generate `projects.id` as UUIDv7 in `Repository.CreateProject` and paginate `GET /v1/projects` with `?cursor=<uuid>&limit=<1..100>` (`p.id < cursor_id ORDER BY p.id DESC`) and `limit + 1` lookahead.
- Replace the `(created_at DESC, id DESC)` index in `003_projects_pagination_idx.sql` with `idx_projects_id_desc` on `projects (id DESC)`.
- Keep `limit + 1` lookahead in `GET /v1/projects/{id}/sandboxes` so `next_cursor` is emitted only when more records exist.
- Configure `zap.NewProductionConfig()` with JSON encoding and `LOG_LEVEL` (default `info`).
- Refactor `internal/config` to parse environment variables via `github.com/kelseyhightower/envconfig`.
- **Out of Scope**: Paginating `GET /v1/plans` or rewriting historical UUIDv4 rows in `projects`.

## Capabilities

### New Capabilities
<!-- None -->

### Modified Capabilities
- `project-tenancy`: Generate UUIDv7 project IDs and paginate `GET /v1/projects` with a UUID cursor (`p.id < cursor_id ORDER BY p.id DESC`) and `limit + 1` lookahead.
- `sandbox-lifecycle`: Update `GET /v1/projects/{id}/sandboxes` to use `limit + 1` lookahead before emitting `next_cursor`.
- `service-observability`: Add `LOG_LEVEL`-driven `zap` JSON logging and `envconfig`-based environment configuration loading.

## Impact

- **Code**: `cmd/api/main.go`, `internal/config`, `internal/domain`, `internal/storage/postgres`, `internal/http/projects.go`, `internal/http/sandboxes.go`.
- **Database**: Updates `003_projects_pagination_idx.sql` and `ListProjectsByUser` / `CreateProject` in `queries.sql`.
- **Docs**: Updates `API.md`, `README.md`, and `docs/sqlc.md`.
