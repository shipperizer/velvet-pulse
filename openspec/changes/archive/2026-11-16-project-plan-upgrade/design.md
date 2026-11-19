# Design

## Context

See `proposal.md` for motivation. Today `internal/domain/models.go` hardcodes sandbox limits in `PlanMaxRunningSandboxes`, and `internal/http/router.go` applies static rate limits (`cfg.UserRateLimit` and `cfg.ProjectRateLimit`) before handler execution. Because `UserRateLimit` (`60` req/min) runs on the outer `/v1` router before `/projects/{id}`, a single user cannot drive `10000` req/min against a `pro` project unless project routes use plan-aware user and project limits.

## Goals / Non-Goals

**Goals:**
- Store plan tiers (`name`, `max_running_sandboxes`, `project_rate_limit_per_min`, `user_rate_limit_per_min`) in PostgreSQL.
- Cache each project's plan limits in Redis (`project:plan:<project_id>`) so `/v1/projects/{id}/*` rate limiting never queries PostgreSQL on cache hits.
- Restrict `PATCH /v1/projects/{id}/plan` to `project_members.role = 'owner'`.
- Keep top-level routes (`/v1/projects`, `/v1/plans`, `/v1/sandboxes/{id}`) protected by `cfg.UserRateLimit`.

**Non-Goals:**
- Dynamic rate-limit configuration for unauthenticated routes (`/status`, `/metrics`, `/auth/*`).
- Downgrade enforcement that terminates already-running sandboxes when a project moves from `pro` to `free`.

## Decisions

### 1. PostgreSQL `plans` Table and Foreign Key
- **Decision**: Add `002_plans.sql` creating `plans(name TEXT PRIMARY KEY, max_running_sandboxes INT4 NOT NULL, project_rate_limit_per_min INT8 NOT NULL, user_rate_limit_per_min INT8 NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now())`, seed `free` (`5`, `300`, `60`) and `pro` (`50`, `10000`, `10000`), and add a foreign key from `projects(plan)` to `plans(name)`.
- **Rationale**: Guarantees referential integrity and lets `CreateSandboxWithinQuota` join `projects` with `plans` in a single transaction.
- **Alternative**: Keep plans in a YAML config file. Rejected because `sandbox-cli plan create` must create new tiers at runtime without restarting the API container.

### 2. Middleware Split for Plan-Aware Rate Limiting
- **Decision**: Apply `UserEndpointMiddleware` (`cfg.UserRateLimit`) only to top-level `/v1` routes (`/v1/projects`, `/v1/plans`, `/v1/sandboxes/{id}`). On `/v1/projects/{id}/*`, run `RequireMember` first, then `ProjectPlanRateLimitMiddleware`, which looks up the project's `Plan` via `PlanCache` (`project:plan:<project_id>`) and evaluates both the per-user-on-project bucket (`user:<uid>:proj:<id>:<method>:<pattern>`, limit = `plan.UserRateLimitPerMin`) and the per-project bucket (`project:<id>`, limit = `plan.ProjectRateLimitPerMin`).
- **Rationale**: Running `RequireMember` before `ProjectPlanRateLimitMiddleware` prevents non-members from consuming a project's rate-limit budget and lets a `pro` project scale both per-user and per-project limits to `10000` req/min.
- **Alternative**: Run `UserEndpointMiddleware` globally and override it later. Rejected because the outer middleware would already reject the 61st request with `429`.

### 3. Redis Plan Cache (`project:plan:<project_id>`)
- **Decision**: Cache serialized plan limits (`max_running_sandboxes`, `project_rate_limit_per_min`, `user_rate_limit_per_min`) under `project:plan:<project_id>` with a 5-minute TTL. When `PATCH /v1/projects/{id}/plan` updates a project, immediately write the new plan limits to `project:plan:<project_id>`.
- **Rationale**: Matches `RedisMembershipCache` and keeps `/v1/projects/{id}/*` latency under `1ms` at `10000` req/min.

## Risks / Trade-offs

- **[Risk] CLI updates an existing plan's limits while projects are cached in Redis** -> **Mitigation**: Keep `project:plan:<project_id>` TTL short (5 minutes) so updated plan limits propagate automatically.
- **[Risk] Non-owner member calls `PATCH /v1/projects/{id}/plan`** -> **Mitigation**: Check `project_members.role = 'owner'` in PostgreSQL via `sqlc` and return `domain.ErrForbidden` (`403 Forbidden`) when the caller is a regular member.

## Migration Plan

1. Apply `internal/storage/postgres/migrations/002_plans.sql` automatically via `postgres.RunMigrations` on startup.
2. Seed `free` and `pro` rows with `ON CONFLICT (name) DO NOTHING` before adding the `projects_plan_fkey` constraint.
3. Rollback drops `projects_plan_fkey` and the `plans` table if needed.
