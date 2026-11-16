# Proposal

## Why

The E2B Sandbox API service needs project multi-tenancy, sandbox lifecycle endpoints, database persistence via `sqlc`, and Redis rate limiting/quotas to protect the platform from runaway agent loops. This change implements the core domain, PostgreSQL schema and `sqlc` queries, Redis membership cache, and 2-bucket sliding-window rate limiting.

## What Changes

- Add PostgreSQL schema migrations and `sqlc` code generation for `users` (`id`, `sub`, `created_at`), `projects` (`id`, `name`, `plan`, `created_at`), `project_members` (`project_id`, `user_id`, `role`, `created_at`), and `sandboxes` (`id`, `project_id`, `created_by`, `status`, `created_at`, `stopped_at`).
- Add lazy user provisioning middleware that upserts `users` by the JWT `sub` claim and injects the internal `user_id` (UUID) into the request context.
- Add project endpoints:
  - `POST /v1/projects` to create a project and add the caller as owner.
  - `GET /v1/projects` to list projects where the caller is a member.
  - `POST /v1/projects/{id}/members` to add another user (`user_id` UUID) to a project.
- Add Redis project membership caching (`project:members:<project_id>`) updated on project creation and member addition, paired with SQL-layer `user_id` filtering for defense-in-depth.
- Add sandbox endpoints:
  - `POST /v1/projects/{id}/sandboxes` to enforce plan-based concurrent `running` sandbox quotas and create a `running` sandbox record.
  - `GET /v1/projects/{id}/sandboxes` to list sandboxes in a project with cursor pagination.
  - `DELETE /v1/sandboxes/{id}` to transition a sandbox to `stopped` if the caller belongs to the sandbox's project.
- Add a Redis 2-bucket sliding-window rate limiter middleware (using `Pipeline` `INCR`, `EXPIRE`, and `GET` with Go weighting, no Lua scripts) enforcing per-project and per-user/endpoint limits with `X-RateLimit-*` and `Retry-After` headers.
- Update `GET /status` to verify both PostgreSQL and Redis connectivity.
- **Out of Scope**: Real VM/Firecracker sandbox orchestration, billing webhooks, and external identity provider sync beyond Ory Hydra JWT `sub`.

## Capabilities

### New Capabilities
- `project-tenancy`: Lazy user provisioning (`users.sub`), project creation/listing, member management (`user_id`), Redis membership set cache, and SQL-level tenancy enforcement.
- `sandbox-lifecycle`: Creating, listing, and stopping project sandboxes with plan-based concurrent `running` sandbox quotas.
- `rate-limiting`: Redis 2-bucket sliding-window rate limiting per project and per user/endpoint without Lua scripts.

### Modified Capabilities
- `service-observability`: Update `GET /status` readiness check to verify both PostgreSQL and Redis connectivity.

## Impact

- **Code**: New packages under `internal/domain/`, `internal/storage/postgres/`, `internal/ratelimit/`, and new handlers/middleware in `internal/http/` and `internal/auth/`.
- **Database & Cache**: Adds SQL migrations, `sqlc.yaml`, generated `sqlc` package, Redis membership sets, and Redis sliding-window counters.
- **Dependencies**: Adds `github.com/jackc/pgx/v5` and `github.com/testcontainers/testcontainers-go/modules/postgres`.
- **Configuration & Docs**: Adds `DATABASE_URL` and rate-limit/quota settings in `internal/config/`, `docker-compose.yml`, `k8s/`, and `README.md`.
