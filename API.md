# E2B Sandbox API Reference

All `/v1/*` and `/auth/me` endpoints require an Ory Hydra RS256 JWT in the `Authorization: Bearer <token>` header.

## Observability
- **`GET /status`** (unauthenticated)
  - Pings PostgreSQL and Redis within a bounded timeout.
  - Responses: `200 OK` `{"status":"ok"}` or `503 Service Unavailable` `{"status":"degraded"}`.
- **`GET /metrics`** (unauthenticated)
  - Exposes Prometheus Go runtime, process, and `http_request_duration_seconds` metrics (`text/plain`).
- **`GET /version`** (unauthenticated)
  - Returns the running service version (`200 OK` `{"version":"0.1.0"}`).

## Authentication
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

## Projects (`/v1`, requires `Authorization: Bearer <token>`)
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
- **`GET /v1/projects?cursor=<uuid>&limit=<1..100>`** (default `limit=50`)
  - Response (`200 OK`):
    ```json
    {
      "projects": [
        {
          "id": "<project-uuidv7>",
          "name": "my-project",
          "plan": "free",
          "created_at": "2026-11-16T13:00:00Z"
        }
      ],
      "next_cursor": "<last-project-uuid>"
    }
    ```
  - `next_cursor` is the last returned project UUIDv7 and is omitted when no more projects exist beyond the current page (`limit + 1` lookahead).
  - Errors: `400 Bad Request` (invalid `cursor` or `limit` outside `1..100`).
- **`POST /v1/projects/{id}/members`** (project members only)
  - Request: `{"user_id": "<target-user-uuid>"}`
  - Response (`201 Created`): `{"project_id": "<project-uuid>", "user_id": "<target-user-uuid>"}`
  - Errors: `403 Forbidden` (non-member), `404 Not Found` (unknown `user_id`).
- **`PATCH /v1/projects/{id}/plan`** (project `owner` only)
  - Request: `{"plan": "pro"}`
  - Response (`200 OK`): updated project JSON with `"plan": "pro"`.
  - Errors: `400 Bad Request` (unknown or empty plan), `403 Forbidden` (non-owner or non-member), `404 Not Found` (missing project).

## Plans (`/v1`, requires `Authorization: Bearer <token>`)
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

## Sandboxes (`/v1`, requires `Authorization: Bearer <token>`)
- **`POST /v1/projects/{id}/sandboxes`** (project members only)
  - Enforces plan concurrent `running` sandbox quota (`free`: `5`, `pro`: `50`).
  - Response (`201 Created`):
    ```json
    {
      "id": "<sandbox-uuidv7>",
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
          "id": "<sandbox-uuidv7>",
          "project_id": "<project-uuid>",
          "created_by": "<user-uuid>",
          "status": "running",
          "created_at": "2026-11-16T13:00:00Z"
        }
      ],
      "next_cursor": "<last-sandbox-uuid>"
    }
    ```
  - `next_cursor` is omitted when no more sandboxes exist beyond the current page (`limit + 1` lookahead).
- **`DELETE /v1/sandboxes/{id}`** (owning project members only)
  - Response (`200 OK`):
    ```json
    {
      "id": "<sandbox-uuidv7>",
      "project_id": "<project-uuid>",
      "created_by": "<user-uuid>",
      "status": "stopped",
      "created_at": "2026-11-16T13:00:00Z",
      "stopped_at": "2026-11-16T13:05:00Z"
    }
    ```
  - Errors: `404 Not Found` (missing sandbox or non-member).
