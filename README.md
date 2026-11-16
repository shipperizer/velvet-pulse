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
skaffold dev            # Build e2b-api, deploy k8s/ manifests, and port-forward :18080, :4444, :3000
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
3. **Load Testing with `rakyll/hey` (`scripts/loadtest.sh`, `scripts/loadtest-multiuser.sh`, `scripts/loadtest-highplan.sh`)**:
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
- **Billions of Sandboxes**: `GET /v1/projects/{id}/sandboxes` uses keyset/cursor pagination (`id < cursor_id ORDER BY id DESC`) backed by `(project_id, id DESC)` and `(project_id, status)` composite indexes, ready for PostgreSQL hash/time partitioning and cold archival of `stopped` rows.

### API Reference

#### Observability
- **`GET /status`** (unauthenticated)
  - Pings PostgreSQL and Redis within a bounded timeout.
  - Responses: `200 OK` `{"status":"ok"}` or `503 Service Unavailable` `{"status":"degraded"}`.
- **`GET /metrics`** (unauthenticated)
  - Exposes Prometheus Go runtime and process metrics (`text/plain`).
- **`GET /version`** (unauthenticated)
  - Returns the running service version (`200 OK` `{"version":"0.1.0"}`).

#### Authentication
- **`GET /auth/login`** (unauthenticated)
  - Generates a 32-byte `state`, stores it in Redis (`5m` TTL), sets `HttpOnly` cookie `oauth_state`, and returns `302 Found` to Ory Hydra `/oauth2/auth`.
- **`GET /auth/callback?code=...&state=...`** (requires `oauth_state` cookie)
  - Verifies `state` against the cookie and atomically consumes it from Redis (`GETDEL`).
  - Response (`200 OK`):
    ```json
    {
      "access_token": "<rs256-jwt>",
      "refresh_token": "<refresh-token>",
      "token_type": "Bearer",
      "expires_in": 3600
    }
    ```
  - Errors: `400 Bad Request` (invalid/expired state), `401 Unauthorized` (code exchange failed).
- **`GET /auth/me`** (`Authorization: Bearer <token>`)
  - Response (`200 OK`): `{"sub": "<subject>"}`

#### Projects (`/v1`, requires `Authorization: Bearer <token>`)
- **`POST /v1/projects`**
  - Request: `{"name": "my-project"}`
  - Response (`201 Created`):
    ```json
    {
      "id": "<project-uuid>",
      "name": "my-project",
      "plan": "free",
      "created_at": "2026-11-16T13:00:00Z"
    }
    ```
- **`GET /v1/projects`**
  - Response (`200 OK`):
    ```json
    {
      "projects": [
        {
          "id": "<project-uuid>",
          "name": "my-project",
          "plan": "free",
          "created_at": "2026-11-16T13:00:00Z"
        }
      ]
    }
    ```
- **`POST /v1/projects/{id}/members`** (project members only)
  - Request: `{"user_id": "<target-user-uuid>"}`
  - Response (`201 Created`): `{"project_id": "<project-uuid>", "user_id": "<target-user-uuid>"}`
  - Errors: `403 Forbidden` (non-member), `404 Not Found` (unknown `user_id`).
- **`PATCH /v1/projects/{id}/plan`** (project `owner` only)
  - Request: `{"plan": "pro"}`
  - Response (`200 OK`): updated project JSON with `"plan": "pro"`.
  - Errors: `400 Bad Request` (unknown or empty plan), `403 Forbidden` (non-owner or non-member), `404 Not Found` (missing project).

#### Plans (`/v1`, requires `Authorization: Bearer <token>`)
- **`GET /v1/plans`**
  - Response (`200 OK`):
    ```json
    {
      "plans": [
        {
          "name": "free",
          "max_running_sandboxes": 5,
          "project_rate_limit_per_min": 300,
          "user_rate_limit_per_min": 60
        },
        {
          "name": "pro",
          "max_running_sandboxes": 50,
          "project_rate_limit_per_min": 10000,
          "user_rate_limit_per_min": 10000
        }
      ]
    }
    ```

#### Sandboxes (`/v1`, requires `Authorization: Bearer <token>`)
- **`POST /v1/projects/{id}/sandboxes`** (project members only)
  - Enforces plan concurrent `running` sandbox quota (`free`: `5`, `pro`: `50`).
  - Response (`201 Created`):
    ```json
    {
      "id": "<sandbox-uuid>",
      "project_id": "<project-uuid>",
      "created_by": "<user-uuid>",
      "status": "running",
      "created_at": "2026-11-16T13:00:00Z"
    }
    ```
  - Errors: `403 Forbidden` (non-member), `429 Too Many Requests` (`{"error":"project sandbox quota exceeded"}` or rate limit).
- **`GET /v1/projects/{id}/sandboxes?cursor=<uuid>&limit=<1..100>`** (project members only, default `limit=50`)
  - Response (`200 OK`):
    ```json
    {
      "sandboxes": [
        {
          "id": "<sandbox-uuid>",
          "project_id": "<project-uuid>",
          "created_by": "<user-uuid>",
          "status": "running",
          "created_at": "2026-11-16T13:00:00Z"
        }
      ],
      "next_cursor": "<last-sandbox-uuid>"
    }
    ```
- **`DELETE /v1/sandboxes/{id}`** (owning project members only)
  - Response (`200 OK`):
    ```json
    {
      "id": "<sandbox-uuid>",
      "project_id": "<project-uuid>",
      "created_by": "<user-uuid>",
      "status": "stopped",
      "created_at": "2026-11-16T13:00:00Z",
      "stopped_at": "2026-11-16T13:05:00Z"
    }
    ```
  - Errors: `404 Not Found` (missing sandbox or non-member).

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
| `RATE_LIMIT_USER_PER_MIN` | `60` | Per-user/endpoint 60s sliding-window limit |
| `RATE_LIMIT_PROJECT_PER_MIN` | `300` | Per-project 60s sliding-window limit |
| `PLAN_QUOTA_FREE` | _(unset)_ | Optional override for `free` plan sandbox quota (defaults to `plans` table) |
| `PLAN_QUOTA_PRO` | _(unset)_ | Optional override for `pro` plan sandbox quota (defaults to `plans` table) |

### OAuth2 Client (Pre-created)
- **Client ID**: `e2b-assignment`
- **Client Secret**: `e2b-assignment-secret`
- **Redirect URI**: `http://localhost:8080/auth/callback`
- **Scopes**: `openid offline`
