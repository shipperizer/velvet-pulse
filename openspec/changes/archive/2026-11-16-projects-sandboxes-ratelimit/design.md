# Design

## Context

See `proposal.md` for motivation. The API currently exposes `/auth/login`, `/auth/callback`, `/auth/me`, `/status`, and `/metrics`. This design adds PostgreSQL persistence via `jackc/pgx/v5` and `sqlc`, lazy user provisioning, project multi-tenancy with Redis membership caching and SQL-level defense-in-depth, sandbox lifecycle management with plan quotas, and a Lua-free Redis 2-bucket sliding-window rate limiter.

## Goals / Non-Goals

**Goals:**
- Route all PostgreSQL queries through `sqlc`-generated code with embedded schema migrations.
- Provision `users` rows lazily from the validated JWT `sub` claim and attach `user_id` (UUID) to the request context.
- Combine fast Redis project membership checks (`SISMEMBER`) with SQL-level `user_id` joins so every query enforces tenancy.
- Enforce per-user/endpoint and per-project rate limits using a 2-bucket sliding-window counter in Go (`INCR`, `EXPIRE`, `GET` pipeline, zero Lua scripts).
- Enforce concurrent `running` sandbox quotas per project plan (`free`: 5, `pro`: 50) inside an atomic SQL CTE/insert via `sqlc`.

**Non-Goals:**
- Real Firecracker/VM scheduling or hypervisor calls.
- Distributed multi-region database sharding in code (documented in architecture notes).

## Decisions

### 1. Schema & `sqlc` Queries (`internal/storage/postgres/`)
- **Decision**: Embed SQL migrations in `internal/storage/postgres/migrations/` (`001_init.sql`) and apply them on startup (and in `testcontainers-go` integration tests). Define tables:
  - `users (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), sub TEXT UNIQUE NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now())`
  - `projects (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), name TEXT NOT NULL, plan TEXT NOT NULL DEFAULT 'free', created_at TIMESTAMPTZ NOT NULL DEFAULT now())`
  - `project_members (project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE, user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE, role TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY (project_id, user_id))`
  - `sandboxes (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE, created_by UUID NOT NULL REFERENCES users(id), status TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), stopped_at TIMESTAMPTZ)` with composite indexes on `(project_id, status)` and `(project_id, created_at DESC, id DESC)`.
- **Rationale**: Uses `users.sub` as requested, indexes hot tenancy and quota paths, and keeps all SQL inside `sqlc` queries.

### 2. Defense-in-Depth Project Authorization (Redis Set + SQL `user_id` Join)
- **Decision**: Store member `user_id` UUIDs in Redis key `project:members:<project_id>` (Set with 15-minute TTL).
  - On project creation (`POST /v1/projects`) and member addition (`POST /v1/projects/{id}/members`), add `user_id` via `SADD` and refresh `EXPIRE`.
  - In `ProjectMemberMiddleware`, run a pipeline (`EXISTS` + `SISMEMBER`). On `EXISTS == 1`, authorize if `SISMEMBER == 1`. On cache miss (`EXISTS == 0`), fetch member UUIDs from PostgreSQL via `sqlc`, populate the Redis set (`SADD` + `EXPIRE`), and check membership.
  - Every downstream `sqlc` query (`AddProjectMember`, `CreateSandboxWithinQuota`, `ListSandboxesForMember`, `StopSandboxForMember`) also joins or checks `project_members WHERE user_id = $user_id`.
- **Rationale**: Rejects unauthorized traffic at the Redis edge in `<1ms` while guaranteeing PostgreSQL never leaks cross-tenant data even if Redis is flushed or stale.

### 3. Atomic Plan Quota Check in `sqlc`
- **Decision**: Enforce the project's concurrent `running` sandbox quota inside a single `sqlc` query (`CreateSandboxWithinQuota`) that locks the `projects` row (`SELECT plan FROM projects WHERE id = $1 FOR UPDATE`), checks `EXISTS (SELECT 1 FROM project_members WHERE project_id = $1 AND user_id = $2)`, counts `running` sandboxes (`SELECT COUNT(*) FROM sandboxes WHERE project_id = $1 AND status = 'running'`), and inserts the new `running` sandbox only when `count < max_running`.
- **Rationale**: Serializes concurrent sandbox creation per project row without global locks and avoids Redis/DB quota drift.

### 4. Lua-Free 2-Bucket Sliding-Window Rate Limiter (`internal/ratelimit/`)
- **Decision**: For any scope key `<scope>` and current UTC minute `M = now.Unix() / 60`, execute a single `go-redis` `Pipeline`:
  1. `INCR rl:<scope>:<M>`
  2. `EXPIRE rl:<scope>:<M> 120s`
  3. `GET rl:<scope>:<M-1>`
  Compute the rolling 60-second estimate in Go:
  `weight := float64(60 - (now.Unix() % 60)) / 60.0`
  `estimate := int64(math.Floor(float64(prevCount)*weight)) + currCount`
  Apply two middlewares:
  - Per-user + route pattern (`rl:user:<user_id>:<method>:<route_pattern>`) on all `/v1/*` routes.
  - Per-project (`rl:proj:<project_id>`) on `/v1/projects/{id}/*` routes.
- **Rationale**: Eliminates Lua scripts, uses `O(1)` memory (two integers per active scope), and cannot leak counters when a pod crashes because keys never require `DECR` and expire in 120 seconds.

## Risks / Trade-offs

- **[Risk] Redis cache miss or transient Redis error during membership check** -> **Mitigation**: Fall back to the `sqlc` membership query when Redis is unavailable or misses, and log the Redis warning at the edge.
- **[Risk] Concurrent `POST /v1/projects/{id}/sandboxes` race past quota** -> **Mitigation**: Lock the parent `projects` row (`FOR UPDATE`) inside the `sqlc` quota-checked insert so concurrent inserts on the same project serialize cleanly.
