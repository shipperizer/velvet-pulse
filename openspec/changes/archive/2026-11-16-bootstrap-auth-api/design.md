# Design

## Context

See `proposal.md` for motivation. The repository currently contains `docker-compose.yml` (PostgreSQL, Redis, Ory Hydra), `Makefile`, and `AGENTS.md`. We must bootstrap the Go module, HTTP server, OAuth2 handlers, Bearer JWT middleware, and observability routes while obeying all `AGENTS.md` rules (no global state, no `init()`, bounded network timeouts, standard library `testing` only).

## Goals / Non-Goals

**Goals:**
- Provide a clean dependency-injected server bootstrap in `cmd/api/main.go`.
- Prevent login CSRF and state replay by combining an `HttpOnly` cookie with an atomic Redis `GETDEL` check.
- Validate RS256 Bearer tokens using a cached JWKS keyset with background refresh tied to the application context.
- Expose `/status` and `/metrics` without global state.

**Non-Goals:**
- PostgreSQL connection setup, schema migrations, or `sqlc` code generation.
- Persistent user records or session storage beyond returning Hydra tokens.
- Rate limiting and project/sandbox endpoints.

## Decisions

### 1. Double-Submit State Store (Cookie + Redis `GETDEL`)
- **Decision**: On `GET /auth/login`, generate 32 random bytes (base64url-encoded), store `oauth:state:<state> = "1"` in Redis with a 5-minute TTL, and set an `HttpOnly`, `SameSite=Lax`, `Max-Age=300` cookie named `oauth_state`. On `GET /auth/callback`, verify the query `state` equals the cookie value, then execute `GETDEL oauth:state:<state>` in Redis.
- **Rationale**: The cookie binds the flow to the initiating browser (blocking login CSRF). Redis enforces single-use consumption across multiple stateless API replicas.
- **Alternatives considered**: Cookie-only state (allows replay within the TTL window) or Redis-only state (vulnerable to login CSRF).

### 2. JWKS Caching with `github.com/lestrrat-go/jwx/v2`
- **Decision**: Use `jwx/v2/jwk.Cache` registered with Hydra's JWKS URL (`HYDRA_JWKS_URL`, default `http://localhost:4444/.well-known/jwks.json`) and a bounded `*http.Client{Timeout: 5 * time.Second}`. Validate tokens with `jwt.Parse` enforcing `jwa.RS256`, `jwt.WithIssuer(cfg.HydraIssuerURL)`, `jwt.WithValidate(true)`, and a non-empty `sub` claim.
- **Rationale**: `jwx/v2` manages background JWKS refresh tied to a `context.Context` and enforces cryptographic algorithm constraints cleanly.
- **Alternatives considered**: Fetching JWKS on every request (adds latency and load on Hydra) or `golang-jwt/jwt/v5` + `keyfunc/v3` (requires more boilerplate for custom HTTP timeouts).

### 3. Split Hydra Public and Internal URLs
- **Decision**: Configure `HYDRA_PUBLIC_URL` (default `http://localhost:4444`, used for browser redirects and expected JWT `iss`) separately from `HYDRA_INTERNAL_URL` (default `http://localhost:4444`, used for server-to-server `/oauth2/token` and `/.well-known/jwks.json` requests).
- **Rationale**: Browser clients always reach Hydra on `localhost:4444`, while containerized API instances can reach Hydra via internal Docker DNS (`http://hydra:4444`) while still validating `iss: http://localhost:4444`.

### 4. Isolated Prometheus Registry
- **Decision**: Create an explicit `prometheus.NewRegistry()` in the server constructor, register `collectors.NewGoCollector()` and `collectors.NewProcessCollector(collectors.ProcessCollectorOpts{})`, and mount `promhttp.HandlerFor(reg, promhttp.HandlerOpts{})` at `GET /metrics`.
- **Rationale**: Complies with the `AGENTS.md` ban on global state and allows multiple server instances in tests without duplicate registration panics.

### 5. Package Layout & Interfaces
- `cmd/api/main.go`: Parses environment config, initializes Redis, JWKS cache, OAuth2 service, router, and `http.Server`, and handles `SIGINT`/`SIGTERM` graceful shutdown.
- `internal/auth/`:
  - `interfaces.go`: `StateStore`, `TokenExchanger`, and `TokenValidator` interfaces (`go:generate mockgen`).
  - `state.go`: Redis `StateStore` implementation with bounded context timeouts.
  - `oauth.go`: OAuth2 config wrapper and `/auth/login`, `/auth/callback`, `/auth/me` handlers.
  - `middleware.go`: Bearer JWT validation middleware and context helpers (`SubjectFromContext`).
- `internal/http/`:
  - `router.go`: `chi/v5` router wiring `/status`, `/metrics`, `/auth/login`, `/auth/callback`, and protected `/auth/me`.

## Risks / Trade-offs

- **[Risk] Hydra JWKS endpoint is temporarily unavailable at startup** -> **Mitigation**: Perform an initial bounded `jwk.Cache.Refresh(ctx, url)` on startup or first request with a 5-second timeout and fail fast with a clear error log if Hydra is down.
- **[Risk] Unbounded upstream calls stall HTTP workers** -> **Mitigation**: Inject `*http.Client{Timeout: 5 * time.Second}` into `oauth2.HTTPClient` context and `jwk.WithHTTPClient`, and wrap every Redis call in `context.WithTimeout(r.Context(), 2*time.Second)`.
