# Using `sqlc` in This Repository

All PostgreSQL queries in this service are generated with [`sqlc`](https://sqlc.dev/) using `jackc/pgx/v5`. Writing raw ad-hoc SQL strings in Go application code is prohibited by [AGENTS.md](file:///home/shipperizer/shipperizer/e2b/AGENTS.md).

## Layout

| Path | Purpose |
|---|---|
| [sqlc.yaml](file:///home/shipperizer/shipperizer/e2b/sqlc.yaml) | `sqlc` configuration (PostgreSQL engine, `pgx/v5`, UUID & timestamp type overrides) |
| [internal/storage/postgres/migrations/](file:///home/shipperizer/shipperizer/e2b/internal/storage/postgres/migrations) | Ordered SQL schema migrations (`001_init.sql`, `002_plans.sql`, `003_projects_pagination_idx.sql`, ...) |
| [internal/storage/postgres/queries/queries.sql](file:///home/shipperizer/shipperizer/e2b/internal/storage/postgres/queries/queries.sql) | Annotated SQL queries (`-- name: <FuncName> :one\|:many\|:exec\|:execrows`) |
| [internal/storage/postgres/sqlcdb/](file:///home/shipperizer/shipperizer/e2b/internal/storage/postgres/sqlcdb) | Generated Go code (`DO NOT EDIT` manually) |
| [internal/storage/postgres/repository.go](file:///home/shipperizer/shipperizer/e2b/internal/storage/postgres/repository.go) | Repository wrapper enforcing timeouts, transactions, and domain error mapping |

## Type Overrides (`sqlc.yaml`)

`sqlc.yaml` maps PostgreSQL types to standard Go types:
- `uuid` -> `github.com/google/uuid.UUID`
- `timestamptz` -> `time.Time`

Nullable columns (e.g., `stopped_at`) and nullable parameters (e.g., `sqlc.narg('cursor_id')::uuid`) use `pgtype.Timestamptz` / `pgtype.UUID`.

## Workflow: Adding or Changing Queries

1. **Schema change** (if needed): add a new numbered migration file in `internal/storage/postgres/migrations/` (for example, `003_add_index.sql`).
2. **Add/update query**: edit `internal/storage/postgres/queries/queries.sql`:
   ```sql
   -- name: GetUserBySub :one
   SELECT id, sub, created_at
   FROM users
   WHERE sub = $1;
   ```
3. **Regenerate Go code**:
   ```bash
   make sqlc
   ```
4. **Wrap in `Repository`**: expose the query through `internal/storage/postgres/repository.go` with a bounded `context.WithTimeout` and map `pgx.ErrNoRows` to `domain.ErrNotFound` / `domain.ErrForbidden` as appropriate.
5. **Verify**:
   ```bash
   make test
   ```
