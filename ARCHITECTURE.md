# Scale & Architecture Analysis

This document analyzes how the E2B Sandbox API service behaves at **millions of users** and **billions of sandboxes**, what is already built for that scale, and what changes next as traffic grows.

## 1. Current Foundations (Implemented)

- **Stateless Compute**: API replicas share no in-memory session state. JWT validation uses cached Hydra JWKS (`jwx/v2`), OAuth `state` uses Redis `GETDEL`, user `sub -> user_id` lookups are cached in Redis (`user:sub:<sub>`), and rate limits live in Redis.
- **O(1) Lua-Free Rate Limiting**: The 2-bucket sliding-window limiter (`rl:<scope>:<unix_minute>`) stores at most two integers per active user/route or project, auto-expires in 120s, and runs in one Redis `Pipeline` round-trip.
- **Two-Layer Tenancy**: Redis `project:members:<project_id>` sets authorize `/v1/projects/{id}/*` in `<1ms`, while `sqlc` queries still scope by `user_id` as defense-in-depth.
- **Chronological Cursor Pagination & Composite Indexes**: Sandboxes use time-ordered UUIDv7 identifiers, and `GET /v1/projects/{id}/sandboxes` uses keyset pagination (`id < cursor_id ORDER BY id DESC`) backed by `(project_id, id DESC)` and `(project_id, status)` indexes, avoiding `OFFSET` full scans.
- **Safe Schema Migrations**: `cmd/migrate` acquires a PostgreSQL advisory lock and tracks applied files in `schema_migrations`.

## 2. Bottlenecks at Billions of Sandboxes & Millions of Users

| Component | Bottleneck at Scale | Impact |
|---|---|---|
| `sandboxes` table | Single Postgres table with billions of rows (mostly `stopped`) | Index bloat (`B-tree` depth), slower `VACUUM`, and larger backups |
| `CreateSandboxWithinQuota` | `SELECT ... FOR UPDATE` + `COUNT(*)` on `sandboxes` | Serializes all creates in a single hot project and scans active rows |
| Single Redis instance | Memory & single-thread CPU ceiling on hot `rl:*` and `project:members:*` keys | Increased p99 latency or eviction under high QPS |
| Read traffic (`GET`) | All reads hit the primary Postgres instance | Primary CPU saturation from list queries |

## 3. Evolution Path for Massive Scale

1. **Partitioning & Cold Archival for `sandboxes`**:
   - Partition `sandboxes` by `HASH (project_id)` (or range by `created_at` + subpartition by `project_id`) so hot `running` indexes stay in RAM.
   - Periodically move `stopped` sandboxes older than N days to object storage (Parquet/Iceberg) or a cold archive table to keep the operational table small.
2. **Sharding & Read Replicas**:
   - Route `GET /v1/projects` and `GET /v1/projects/{id}/sandboxes` to PostgreSQL read replicas.
   - Shard PostgreSQL by `project_id` (e.g., Citus or application-level shard routing) since every sandbox and membership query is already scoped by `project_id`.
3. **High-QPS Quota Accounting**:
   - Maintain a Redis `running_sandboxes:<project_id>` counter (reconciled periodically against Postgres) or a dedicated `project_quotas` summary row (`running_count INT`) updated atomically on create/stop, eliminating `COUNT(*)` scans.
4. **Redis Cluster**:
   - Partition Redis keys by `{project_id}` hash tags (`rl:proj:{<project_id>}:<min>`, `project:members:{<project_id>}`) so Redis Cluster scales horizontally without cross-slot pipeline errors.
