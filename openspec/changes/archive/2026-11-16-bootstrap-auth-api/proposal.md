# Proposal

## Why

The E2B Sandbox API service needs an HTTP server entrypoint with OAuth2 authentication and operational endpoints before we add project and sandbox resources. This change builds the Go `chi/v5` server, Ory Hydra OAuth2 login flow, Bearer JWT middleware, `/status` readiness check, and `/metrics` Prometheus endpoint.

## What Changes

- Add Go module and `chi/v5` HTTP server entrypoint in `cmd/api/main.go` with graceful `SIGTERM`/`SIGINT` shutdown.
- Add `GET /auth/login` to start the Ory Hydra authorization-code flow, store a one-time `state` in Redis, and set an `HttpOnly` `oauth_state` cookie.
- Add `GET /auth/callback` to verify both the `oauth_state` cookie and the Redis `state` (atomic `GETDEL`), exchange the authorization code for tokens, and return a JSON payload with `access_token`, `refresh_token`, `token_type`, and `expires_in`.
- Add Bearer JWT authentication middleware that extracts `Authorization: Bearer <token>`, validates the RS256 signature against Ory Hydra's cached JWKS (`/.well-known/jwks.json`), verifies `iss`, `exp`, `nbf`, and `sub` claims, and injects the `sub` claim into the request context.
- Add `GET /auth/me` protected by the Bearer JWT middleware to return the authenticated subject (`{"sub": "..."}`).
- Add `GET /status` to check Redis connectivity with a bounded context timeout.
- Add `GET /metrics` to expose Prometheus Go runtime and process metrics using a dedicated registry.
- **Out of Scope**: PostgreSQL schema migrations, `sqlc` queries, user database provisioning, project endpoints, and sandbox endpoints.

## Capabilities

### New Capabilities
- `user-auth`: OAuth2 authorization-code login (`/auth/login`, `/auth/callback`) with Redis + cookie `state` validation and RS256 Bearer JWT middleware.
- `service-observability`: Readiness check (`GET /status`) and Prometheus Go/process metrics (`GET /metrics`).

### Modified Capabilities
<!-- None: no existing specs in this repository. -->

## Impact

- **Code**: New Go packages under `cmd/api/`, `internal/auth/`, and `internal/http/`.
- **Dependencies**: `github.com/go-chi/chi/v5`, `golang.org/x/oauth2`, `github.com/lestrrat-go/jwx/v2`, `github.com/redis/go-redis/v9`, and `github.com/prometheus/client_golang`.
- **External Services**: Connects to Redis (`localhost:6379`) and Ory Hydra (`http://localhost:4444`) from `docker-compose.yml`.
