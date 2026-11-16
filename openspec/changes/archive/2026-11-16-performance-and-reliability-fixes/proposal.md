# Proposal

## Why

The API currently writes to PostgreSQL on every `/v1/*` request during user provisioning, orders sandbox cursor pagination by random UUIDv4, overrides database `plans` quotas with default environment variables, allows unbounded Prometheus route labels on 404 requests, and re-executes all SQL migration files without version tracking. This change fixes these hot-path, correctness, and reliability issues.

## What Changes

- Cache `user:sub:<sub> -> <user_uuid>` in Redis and read existing users via `SELECT` before inserting (`ON CONFLICT (sub) DO NOTHING`) so repeat `/v1/*` requests avoid PostgreSQL writes.
- Generate time-ordered UUIDv7 (`uuid.NewV7()`) for new sandboxes so keyset pagination (`s.id < cursor_id ORDER BY s.id DESC`) returns sandboxes in newest-first order.
- Make the PostgreSQL `plans` table the primary source of truth for `max_running_sandboxes`, using `PLAN_QUOTA_*` environment variables only when explicitly set by the operator.
- Bound the Prometheus `http_request_duration_seconds` `route` label to `"unmatched"` when `chi.RouteContext` has no matched route pattern, and enforce a 1 MB request body limit (`http.MaxBytesReader`).
- Track applied SQL migration filenames in a `schema_migrations` table protected by a PostgreSQL transaction-level advisory lock.

## Capabilities

### New Capabilities
<!-- None -->

### Modified Capabilities
- `project-tenancy`: Cache `sub -> user_id` in Redis and avoid PostgreSQL row updates on repeat requests.
- `sandbox-lifecycle`: Use time-ordered UUIDv7 for sandbox IDs and respect `plans.max_running_sandboxes` unless an explicit env override is set.
- `service-observability`: Normalize unmatched route labels to `"unmatched"` in the HTTP duration histogram.
- `database-migrations`: Record applied migrations in `schema_migrations` under a PostgreSQL advisory lock.

## Impact

- **Code**: `internal/auth`, `internal/config`, `internal/http`, `internal/storage/postgres`.
- **Database**: Adds `schema_migrations` tracking table in `RunMigrations` and read-first `UpsertUserBySub`.
