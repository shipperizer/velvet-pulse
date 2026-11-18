# E2B Sandbox API Service

Public API service for E2B sandboxes: OAuth2/JWT authentication, project tenancy, rate limiting/quotas, and sandbox lifecycle management.

## Requirements

### Core Domain
- **Users**: Sign in with OAuth2 (Ory Hydra) and authenticate API requests with RS256 JWT Bearer tokens.
- **Projects**: Tenancy unit. A user can own or belong to many projects, and a project can be shared by many users.
- **Sandboxes**: Always run inside a project. Only project members can access a project and its sandboxes.

### API Endpoints
- Observability: `GET /status`, `GET /metrics`, `GET /version`
- OAuth2 authorization-code flow: `GET /auth/login`, `GET /auth/callback`, `GET /auth/me`
- Plan catalog: `GET /v1/plans`
- Project management: `POST /v1/projects`, `GET /v1/projects`, `POST /v1/projects/{id}/members`, `PATCH /v1/projects/{id}/plan`
- Sandbox management:
  - `POST /v1/projects/{id}/sandboxes` — create a sandbox record (lifecycle: `running`, `stopped`)
  - `GET /v1/projects/{id}/sandboxes` — list the project's sandboxes
  - `DELETE /v1/sandboxes/{id}` — stop a sandbox

### Technical & Architectural Constraints
- **Language**: Go
- **Database**: PostgreSQL with **sqlc**-generated code and **schema migrations** included
- **Cache / Rate Limiting**: Redis
- **Auth Provider**: Ory Hydra (pre-configured in `docker-compose.yml`)
- **Scale & Architecture**: Design for millions of users and billions of sandboxes (document trade-offs and future improvements in a short architecture note).

## Local Development

### Podman Setup
This environment uses Podman. Export `DOCKER_HOST` (handled automatically by the `Makefile`):
```bash
export DOCKER_HOST="unix://${XDG_RUNTIME_DIR}/podman/podman.sock"
```

### Start the Stack
```bash
make up
```

### Running Services
| Service | URL | Notes |
|---|---|---|
| PostgreSQL | `postgres://e2b:e2b@localhost:5432/e2b` | Application database |
| Redis | `localhost:6379` | No auth |
| Ory Hydra (public) | `http://localhost:4444` | `/oauth2/auth`, `/oauth2/token`, `/userinfo`, `/.well-known/openid-configuration`, `/.well-known/jwks.json` |
| Ory Hydra (admin) | `http://localhost:4445` | Used by consent app & bootstrap |
| Demo login page | `http://localhost:3000` | Test user: `foo@bar.com` / `foobar` |

### Bootstrap & Deployment

#### Docker Compose (Podman)
```bash
export DOCKER_HOST="unix://${XDG_RUNTIME_DIR}/podman/podman.sock" # handled automatically by make
make up          # Build e2b-api (distroless) and start Postgres, Redis, Hydra, and API on :18080
make ps          # Check running containers
make logs        # Tail logs
```
To override the exposed host port (default `18080`):
```bash
API_PORT=8080 make up
```

#### Kubernetes (Skaffold + Kustomize)
```bash
kubectl kustomize k8s/  # Validate rendered Kubernetes manifests

# For local containerd clusters (e.g., k0s) with Podman:
podman run -d --name local-registry --restart=always -p 5000:5000 docker.io/library/registry:2
DOCKER_HOST=unix:///run/user/$(id -u)/podman/podman.sock skaffold dev --default-repo=localhost:5000 --port-forward
# Port-forwards :18080 (e2b-api), :4444 (hydra), :3000 (hydra-login-consent), :15432 (postgres)
# Run scripted tests against it: ./scripts/smoke-e2e.sh && ./scripts/loadtest.sh
```

#### Local Go Binary
```bash
make build       # Build bin/e2b-api and bin/e2b-cli
make run         # Run the Go API server directly on :8080
make test-short  # Run unit tests with coverage
make test        # Run all tests (unit + testcontainers integration tests) with coverage
make govulncheck # Run Go vulnerability check
```

#### CLI (`cmd/cli`)
Manage users directly in PostgreSQL and issue development-only JWTs for local testing:
```bash
# User management (uses DATABASE_URL)
go run ./cmd/cli user create alice@example.com
go run ./cmd/cli user list
go run ./cmd/cli user delete <user_id>

# Plan tier management (uses DATABASE_URL)
go run ./cmd/cli plan list
go run ./cmd/cli plan create enterprise --max-sandboxes 200 --project-rate-limit 50000 --user-rate-limit 20000

# Development-only JWT issuance (requires --dev; refuses in production)
go run ./cmd/cli token issue --dev --subject alice@example.com
```
`token issue` is strictly for local development and integration testing; it refuses to run when `--dev` is omitted, `COOKIE_SECURE=true`, or `APP_ENV`/`ENV`/`GO_ENV` is `production`/`prod`.

### Verification & Load Testing
1. **Fetch an Access Token (`scripts/get-token.sh`)**:
   - Automates the Ory Hydra login (`foo@bar.com` / `foobar`) and consent flow via Python stdlib:
     ```bash
     export TOKEN="$(./scripts/get-token.sh)"
     ```
2. **End-to-End Smoke Test (`scripts/smoke-e2e.sh`)**:
   - Visit `http://localhost:18080/auth/login` in your browser, sign in (`foo@bar.com` / `foobar`), and copy `access_token`.
   - Run:
     ```bash
     TOKEN='<access_token>' ./scripts/smoke-e2e.sh
     ```
2. **HTTPie Quick Commands**:
   ```bash
   http :18080/status
   http POST :18080/v1/projects "Authorization:Bearer $TOKEN" name=my-project
   http POST :18080/v1/projects/<project_id>/sandboxes "Authorization:Bearer $TOKEN"
   http DELETE :18080/v1/sandboxes/<sandbox_id> "Authorization:Bearer $TOKEN"
   ```
3. **Load Testing with `rakyll/hey` (`scripts/loadtest.sh`, `scripts/loadtest-multiuser.sh`, `scripts/loadtest-highplan.sh`, `scripts/loadtest-ultra-concurrent.sh`)**:
   ```bash
   go install github.com/rakyll/hey@latest
   TOKEN='<access_token>' REQUESTS=200 CONCURRENCY=20 ./scripts/loadtest.sh
   TOKEN_A='<jwt1>' TOKEN_B='<jwt2>' ./scripts/loadtest-multiuser.sh
   TOKEN='<access_token>' REQUESTS=10000 CONCURRENCY=200 ./scripts/loadtest-highplan.sh
   ```

### Project Quotas & Rate Limits
Two independent limits govern project capacity and API throughput:

1. **Concurrent Running Sandbox Quota (per project plan)**
   - Projects created via `POST /v1/projects` default to `plan = "free"`.
   - Plan limits (`PlanMaxRunningSandboxes` in `internal/domain/models.go`):
     - `free` (default): `5` concurrent `running` sandboxes.
     - `pro`: `50` concurrent `running` sandboxes.
   - To upgrade an existing project to `pro` via the API (as project `owner`):
     ```bash
     http PATCH :18080/v1/projects/<project_id>/plan "Authorization:Bearer $TOKEN" plan=pro
     ```

2. **API Request Rate Limits (60s sliding window in Redis)**
   - Configured via environment variables on the API service:
     - `RATE_LIMIT_USER_PER_MIN` (default `60`): per-user, per-endpoint requests per minute.
     - `RATE_LIMIT_PROJECT_PER_MIN` (default `300`): per-project requests per minute.
   - To raise rate limits for high-throughput testing (such as `scripts/loadtest-highplan.sh`):
     ```bash
     RATE_LIMIT_USER_PER_MIN=10000 RATE_LIMIT_PROJECT_PER_MIN=10000 make up
     ```

### Scale & Architecture Notes
See [ARCHITECTURE.md](file:///home/shipperizer/shipperizer/e2b/ARCHITECTURE.md) for the full analysis of scaling to **millions of users and billions of sandboxes**. Key highlights:
- **Stateless Horizontal Scaling**: JWT validation uses cached Hydra JWKS (`jwx/v2`), OAuth `state` uses Redis `GETDEL`, and rate limits use Redis 2-bucket sliding windows (`INCR` + `EXPIRE` + `GET` pipeline, zero Lua scripts).
- **Two-Layer Tenancy**: Redis `project:members:<project_id>` sets authorize `/v1/projects/{id}/*` in `<1ms`, while `sqlc` queries also join/filter by `user_id` for defense-in-depth.
- **Keyset Pagination**: Both `GET /v1/projects` and `GET /v1/projects/{id}/sandboxes` use time-ordered UUIDv7 identifiers (`id < cursor_id ORDER BY id DESC`) backed by `idx_projects_id_desc`, `(project_id, id DESC)`, and `(project_id, status)` indexes, with `limit + 1` lookahead so `next_cursor` is emitted only when more records exist.
- **Structured JSON Logging**: `cmd/api` emits JSON logs via `go.uber.org/zap` with configurable `LOG_LEVEL` (default `info`) and declarative env parsing via `kelseyhightower/envconfig`.

### Documentation & References
- **API Reference**: See [API.md](file:///home/shipperizer/shipperizer/e2b/API.md) for all endpoints, request/response payloads, and error codes.
- **Database & `sqlc`**: See [docs/sqlc.md](file:///home/shipperizer/shipperizer/e2b/docs/sqlc.md) for `sqlc` configuration, migrations, and query regeneration (`make sqlc`).
- **Scale & Architecture**: See [ARCHITECTURE.md](file:///home/shipperizer/shipperizer/e2b/ARCHITECTURE.md) for scale analysis.

### Configuration (Environment Variables)
| Variable | Default | Description |
|---|---|---|
| `API_ADDR` | `:8080` | HTTP listen address |
| `DATABASE_URL` | `postgres://e2b:e2b@localhost:5432/e2b?sslmode=disable` | PostgreSQL connection string |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `REDIS_PASSWORD` | `""` | Redis password |
| `HYDRA_PUBLIC_URL` | `http://localhost:4444` | Public Ory Hydra URL (redirects and JWT `iss`) |
| `HYDRA_INTERNAL_URL` | `HYDRA_PUBLIC_URL` | Internal Ory Hydra URL (token & JWKS endpoints) |
| `OAUTH_CLIENT_ID` | `e2b-assignment` | OAuth2 client ID |
| `OAUTH_CLIENT_SECRET` | `e2b-assignment-secret` | OAuth2 client secret |
| `OAUTH_REDIRECT_URL` | `http://localhost:8080/auth/callback` | OAuth2 callback URL |
| `COOKIE_SECURE` | `false` | Set `Secure` flag on `oauth_state` cookie |
| `LOG_LEVEL` | `info` | Minimum `zap` JSON log level (`debug`, `info`, `warn`, `error`) |
| `RATE_LIMIT_USER_PER_MIN` | `60` | Per-user/endpoint 60s sliding-window limit |
| `RATE_LIMIT_PROJECT_PER_MIN` | `300` | Per-project 60s sliding-window limit |
| `PLAN_QUOTA_FREE` | _(unset)_ | Optional override for `free` plan sandbox quota (defaults to `plans` table) |
| `PLAN_QUOTA_PRO` | _(unset)_ | Optional override for `pro` plan sandbox quota (defaults to `plans` table) |

### OAuth2 Client (Pre-created)
- **Client ID**: `e2b-assignment`
- **Client Secret**: `e2b-assignment-secret`
- **Redirect URI**: `http://localhost:8080/auth/callback`
- **Scopes**: `openid offline`
