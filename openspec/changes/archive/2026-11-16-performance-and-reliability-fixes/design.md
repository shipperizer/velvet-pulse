# Design

## Context

See `proposal.md` for motivation. Our codebase review identified hot-path PostgreSQL writes in `ProvisionUser`, random UUIDv4 ordering in sandbox cursor pagination, default config env overrides shadowing the `plans` table, unbounded Prometheus route labels on 404s, and untracked SQL migrations.

## Goals / Non-Goals

**Goals:**
- Eliminate PostgreSQL writes on repeat `/v1/*` requests and cache `sub -> user_id` in Redis.
- Preserve chronological ordering in `GET /v1/projects/{id}/sandboxes` cursor pagination using UUIDv7.
- Use `plans.max_running_sandboxes` from PostgreSQL unless `PLAN_QUOTA_*` is explicitly set in the environment.
- Bound Prometheus `route` labels and HTTP request body sizes.
- Track applied migrations in `schema_migrations` under `pg_advisory_xact_lock`.

**Non-Goals:**
- Changing HTTP endpoint paths or response schemas.

## Decisions

### 1. Read-First User Lookup + Redis `user:sub:<sub>` Cache
- **Decision**: Change `UpsertUserBySub` in `queries.sql` to use `INSERT INTO users (sub) VALUES ($1) ON CONFLICT (sub) DO NOTHING` followed by `SELECT id, sub, created_at FROM users WHERE sub = $1` (or read-first `GetUserBySub` then insert on `pgx.ErrNoRows`). Add an optional Redis cache (`user:sub:<sub>` with 15-minute TTL) in `ProvisionUser`.
- **Rationale**: Avoids MVCC dead tuples and WAL writes on every authenticated request and skips PostgreSQL entirely on Redis cache hits.

### 2. UUIDv7 for Sandbox IDs
- **Decision**: Generate `id := uuid.Must(uuid.NewV7())` in Go when inserting a sandbox (`InsertSandbox` takes `$1` as `id`).
- **Rationale**: UUIDv7 encodes a millisecond Unix timestamp in the high bits, so `WHERE s.id < cursor_id ORDER BY s.id DESC` is strictly chronological without changing the cursor format.

### 3. Explicit-Only `PlanQuotas` Overrides
- **Decision**: Populate `cfg.PlanQuotas["free"]` and `cfg.PlanQuotas["pro"]` in `config.Load` only when `PLAN_QUOTA_FREE` or `PLAN_QUOTA_PRO` is non-empty in the environment.
- **Rationale**: Lets `plans.max_running_sandboxes` in PostgreSQL act as the single source of truth unless an operator explicitly sets an environment override.

### 4. Bounded Prometheus Route Label & Request Body Limit
- **Decision**: In `NewMetricsBundle`, set `route := "unmatched"` when `rctx == nil || rctx.RoutePattern() == ""`. In `NewRouter`, apply `http.MaxBytesReader` (`1 << 20` bytes = 1 MB) middleware.
- **Rationale**: Prevents cardinality explosion from 404 scanners and bounds memory per request.

### 5. `schema_migrations` Table with Advisory Lock
- **Decision**: In `RunMigrations`, acquire `SELECT pg_advisory_xact_lock(72839401)`, create `schema_migrations (version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`, skip versions already present, and insert each newly executed filename.
- **Rationale**: Guarantees each migration file runs once even when multiple migration jobs start concurrently.

## Risks / Trade-offs

- **[Risk] Existing databases already applied `001_init.sql` and `002_plans.sql` before `schema_migrations` existed** -> **Mitigation**: Because `001_init.sql` and `002_plans.sql` are idempotent (`IF NOT EXISTS` / `ON CONFLICT DO NOTHING`), running them once to seed `schema_migrations` is safe on existing databases.
