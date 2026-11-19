# Proposal

## Why

The API currently creates every project on the `free` plan (`5` running sandboxes) and applies static global rate limits (`60` req/min per user and `300` req/min per project). Operators and project owners have no API or CLI command to list plans, define new plan tiers, or upgrade a project to a higher tier such as `pro` (`50` running sandboxes and `10000` req/min).

## What Changes

- **In Scope**:
  - Add a `plans` table in PostgreSQL seeded with `free` (`5` sandboxes, `300` project req/min, `60` user req/min) and `pro` (`50` sandboxes, `10000` project req/min, `10000` user req/min).
  - Add `sandbox-cli plan create` and `sandbox-cli plan list` commands to create and list plan tiers in PostgreSQL.
  - Add `GET /v1/plans` to return all configured plan tiers and their quota and rate-limit values.
  - Add `PATCH /v1/projects/{id}/plan` so a project `owner` can change the project plan and refresh the Redis plan cache (`project:plan:<project_id>`).
  - Update project and user rate limiting on `/v1/projects/{id}/*` and sandbox quota checks to use the project's plan limits via Redis caching and PostgreSQL queries.
- **Out of Scope**:
  - External payment gateway integration or automated billing invoices.
  - Custom per-endpoint rate-limit overrides outside `/v1/projects/{id}/*`.

## Capabilities

### New Capabilities
- `plan-management`: PostgreSQL persistence, CLI commands (`plan create`, `plan list`), and the `GET /v1/plans` API for managing and listing plan tiers.

### Modified Capabilities
- `project-tenancy`: Allow project owners (`role = 'owner'`) to update a project's plan via `PATCH /v1/projects/{id}/plan` and cache the project plan in Redis.
- `rate-limiting`: Enforce plan-specific per-project and per-user rate limits (such as `10000` req/min on `pro`) on `/v1/projects/{id}/*` routes.

## Impact

- **Database**: Adds migration `002_plans.sql` (`plans` table and foreign key from `projects.plan` to `plans.name`) and new `sqlc` queries.
- **Cache**: Adds Redis key `project:plan:<project_id>` for sub-millisecond plan lookup during rate limiting.
- **API**: Adds `GET /v1/plans` and `PATCH /v1/projects/{id}/plan`.
- **CLI**: Adds `sandbox-cli plan create` and `sandbox-cli plan list` in `cmd/cli/`.
