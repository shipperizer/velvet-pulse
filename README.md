# E2B Sandbox API Service

Public API service for E2B sandboxes: OAuth2/JWT authentication, project tenancy, rate limiting/quotas, and sandbox lifecycle management.

## Requirements

### Core Domain
- **Users**: Sign in with OAuth2 (Ory Hydra) and authenticate API requests with RS256 JWT Bearer tokens.
- **Projects**: Tenancy unit. A user can own or belong to many projects, and a project can be shared by many users.
- **Sandboxes**: Always run inside a project. Only project members can access a project and its sandboxes.

### API Endpoints
- OAuth2 authorization-code flow (`/auth/login`, `/auth/callback`, etc.)
- Project management: create project, list projects, add another user to a project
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
skaffold dev     # Build e2b-api, deploy k8s/ manifests, and port-forward :18080, :4444, :3000
```

#### Local Go Binary
```bash
make run         # Run the Go API server directly on :8080
make test-short  # Run unit tests
make test        # Run all tests (unit + testcontainers integration tests)
```

### Implemented Endpoints
- `GET /status` — Readiness check (pings PostgreSQL and Redis; returns `200 OK` or `503 Service Unavailable`)
- `GET /metrics` — Prometheus Go runtime and process metrics
- `GET /auth/login` — Starts Ory Hydra OAuth2 login (stores state in Redis + `oauth_state` cookie)
- `GET /auth/callback` — Verifies state, exchanges code, returns JSON token payload
- `GET /auth/me` — Protected by RS256 Bearer JWT middleware; returns `{"sub": "..."}`
- `POST /v1/projects` — Create a project (caller becomes `owner`)
- `GET /v1/projects` — List projects the caller belongs to
- `POST /v1/projects/{id}/members` — Add a user (`{"user_id": "<uuid>"}`) to a project
- `POST /v1/projects/{id}/sandboxes` — Create a `running` sandbox (enforces plan quota: `free`=5, `pro`=50)
- `GET /v1/projects/{id}/sandboxes` — List project sandboxes (cursor-paginated via `cursor` and `limit`)
- `DELETE /v1/sandboxes/{id}` — Stop a sandbox (transitions to `stopped`)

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

### OAuth2 Client (Pre-created)
- **Client ID**: `e2b-assignment`
- **Client Secret**: `e2b-assignment-secret`
- **Redirect URI**: `http://localhost:8080/auth/callback`
- **Scopes**: `openid offline`
