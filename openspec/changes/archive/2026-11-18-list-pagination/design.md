## Context

1. `GET /v1/projects` was updated to use a base64url `(created_at, id)` cursor because `projects.id` used UUIDv4. Switching `projects.id` to UUIDv7 (`uuid.NewV7()`) makes `projects.id` monotonically time-ordered, matching `sandboxes.id`.
2. `cmd/api/main.go` uses `zap.NewProduction()` (which outputs JSON at `info` level), but does not expose `LOG_LEVEL` via environment variables.
3. `internal/config/config.go` parses environment variables manually instead of using `github.com/kelseyhightower/envconfig`.

## Goals / Non-Goals

**Goals:**
- Generate `projects.id` as UUIDv7 in `Repository.CreateProject` and `CreateProject` SQL query.
- Paginate `GET /v1/projects` with `?cursor=<uuid>&limit=<1..100>` (`p.id < cursor_id ORDER BY p.id DESC`) and `limit + 1` lookahead.
- Keep `limit + 1` lookahead in `GET /v1/projects/{id}/sandboxes`.
- Configure `zap` JSON logging level from `LOG_LEVEL` (default `info`).
- Refactor `internal/config` to use `github.com/kelseyhightower/envconfig`.

**Non-Goals:**
- Paginating `GET /v1/plans`.
- Backfilling existing UUIDv4 rows in `projects`.

## Decisions

### 1. UUIDv7 Project IDs and UUID Cursor for `GET /v1/projects`
- **Decision**: Generate `uuid.NewV7()` in `Repository.CreateProject` and pass `id` into `CreateProject` (`INSERT INTO projects (id, name, plan)`). Update `ListProjectsByUser` to accept `user_id`, `cursor_id` (`pgtype.UUID`), and `limit` (`int32`), filtering `(sqlc.narg('cursor_id')::uuid IS NULL OR p.id < sqlc.narg('cursor_id')::uuid) ORDER BY p.id DESC LIMIT $2`. Replace `idx_projects_created_at_id` in `003_projects_pagination_idx.sql` with `CREATE INDEX IF NOT EXISTS idx_projects_id_desc ON projects (id DESC);`.
- **Rationale**: UUIDv7 embeds a 48-bit millisecond timestamp, so `p.id DESC` orders projects chronologically without composite `(created_at, id)` cursors or base64url encoding.

### 2. Configurable `zap` JSON Logging (`LOG_LEVEL`)
- **Decision**: Add `LogLevel string` (`envconfig:"LOG_LEVEL" default:"info"`) to `config.Config`, validate it with `zapcore.ParseLevel`, and build the logger in `cmd/api/main.go` via `zap.NewProductionConfig()` (JSON encoding) with `cfg.Level = zap.NewAtomicLevelAt(level)`.
- **Rationale**: Keeps structured JSON output in production while letting operators enable `debug` or `warn` without rebuilding.

### 3. `kelseyhightower/envconfig` for `internal/config`
- **Decision**: Annotate `config.Config` fields with `envconfig:"..." default:"..."` tags and call `envconfig.Process("", &cfg)` in `Load`, preserving custom URL, duration, positive-integer, and `LogLevel` validation.
- **Rationale**: Eliminates manual string-to-type helper boilerplate while keeping `Load(getenv)` testable (using `os.Setenv` or a thin lookup wrapper).

## Risks / Trade-offs

- **[Risk] Projects created before this change have UUIDv4 IDs** → **Mitigation**: All new projects receive UUIDv7 IDs; `p.id < cursor_id` remains valid and deterministic for any UUID.
- **[Risk] `envconfig.Process` reads `os.Getenv` directly** → **Mitigation**: Keep `LoadFromEnv()` calling `envconfig.Process("", &cfg)` and let `Load(getenv)` remain testable via `t.Setenv` or explicit map-to-env binding in tests.
