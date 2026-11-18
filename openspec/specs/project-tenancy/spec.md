# project-tenancy Specification

## Purpose

Manages user provisioning from JWT subjects, project creation and listing, project membership sharing, Redis membership caching, and SQL-level tenancy isolation.

## Requirements

### Requirement: Lazy User Provisioning
The system SHALL resolve `user_id` from the authenticated JWT `sub` claim using a Redis cache (`user:sub:<sub>`) and read-first PostgreSQL lookup (`ON CONFLICT (sub) DO NOTHING`), and SHALL inject the `user_id` UUID into the request context before executing `/v1/*` handlers.

#### Scenario: First request from an authenticated subject
- **WHEN** an authenticated client sends a request with a valid JWT `sub` that does not exist in `users`
- **THEN** the system creates a `users` row for that `sub`, caches `user:sub:<sub>` in Redis, and stores the returned `user_id` UUID in the request context

#### Scenario: Repeat request from an existing subject
- **WHEN** an authenticated client sends a request with a JWT `sub` that already exists in `users`
- **THEN** the system resolves the existing `user_id` UUID from Redis or PostgreSQL `SELECT` without updating the `users` row and stores `user_id` in the request context

### Requirement: Project Creation
The system SHALL allow an authenticated user to create a project via `POST /v1/projects`, assign the caller as `owner` in `project_members`, and add the caller `user_id` to the Redis set `project:members:<project_id>`.

#### Scenario: Valid project creation
- **WHEN** an authenticated user sends `POST /v1/projects` with `{"name": "my-project"}`
- **THEN** the system creates the project with default plan `free`, records the caller in `project_members` with role `owner`, adds `user_id` to `project:members:<project_id>`, and responds with `201 Created` and the project JSON

#### Scenario: Missing project name
- **WHEN** an authenticated user sends `POST /v1/projects` with an empty or whitespace-only `name`
- **THEN** the system responds with `400 Bad Request`

### Requirement: Project Listing
The system SHALL return a cursor-paginated list of projects where the caller is a member when the caller sends `GET /v1/projects`. New projects SHALL use time-ordered UUIDv7 identifiers. The endpoint SHALL accept optional `cursor` (project UUID) and `limit` (integer from `1` to `100`, default `50`) query parameters, fetch `limit + 1` rows ordered by `id DESC`, and include `next_cursor` only when more than `limit` rows match.

#### Scenario: List member projects
- **WHEN** an authenticated user sends `GET /v1/projects`
- **THEN** the system responds with `200 OK` and a JSON object containing `projects` (up to `50` projects where the caller `user_id` exists in `project_members`) and an optional `next_cursor`

#### Scenario: Paginate member projects with UUID cursor and limit
- **WHEN** an authenticated user with `3` projects sends `GET /v1/projects?limit=2`
- **THEN** the system queries `limit + 1` rows (`3`), returns the first `2` projects ordered by `id DESC`, and sets `next_cursor` to the UUID string of the second project

#### Scenario: Final page of member projects omits next_cursor
- **WHEN** an authenticated user sends `GET /v1/projects?cursor=<next_cursor>&limit=2` and at most `2` older projects exist
- **THEN** the system returns the remaining projects and omits `next_cursor` from the JSON response

#### Scenario: Invalid project pagination parameters rejected
- **WHEN** an authenticated user sends `GET /v1/projects` with a non-UUID `cursor` or a `limit` outside `1..100`
- **THEN** the system responds with `400 Bad Request`

### Requirement: Project Member Addition
The system SHALL allow an existing project member to add another registered user by `user_id` UUID via `POST /v1/projects/{id}/members` and update the Redis set `project:members:<project_id>`.

#### Scenario: Member adds another user to the project
- **WHEN** a project member sends `POST /v1/projects/{id}/members` with `{"user_id": "<target-uuid>"}` for an existing user
- **THEN** the system inserts the membership into `project_members`, adds `<target-uuid>` to `project:members:<project_id>` in Redis, and responds with `201 Created`

#### Scenario: Non-member attempts to add a user
- **WHEN** a user who is not a member of project `{id}` sends `POST /v1/projects/{id}/members`
- **THEN** the system rejects the request with `403 Forbidden`

#### Scenario: Target user does not exist
- **WHEN** a project member sends `POST /v1/projects/{id}/members` with a `user_id` UUID that does not exist in `users`
- **THEN** the system responds with `404 Not Found`

### Requirement: Two-Layer Project Authorization
The system SHALL verify project membership using the Redis set `project:members:<project_id>` (populating from PostgreSQL on cache miss) and MUST also pass `user_id` to `sqlc` queries so PostgreSQL enforces membership on every project and sandbox operation.

#### Scenario: Cache hit for project member
- **WHEN** a project member sends a request to `/v1/projects/{id}/*` and `user_id` is present in `project:members:<project_id>`
- **THEN** the middleware authorizes the request without querying PostgreSQL for membership, and the downstream `sqlc` query also filters by `user_id`

#### Scenario: Cache miss populates Redis from PostgreSQL
- **WHEN** a project member sends a request to `/v1/projects/{id}/*` and `project:members:<project_id>` does not exist in Redis
- **THEN** the system loads project member UUIDs from PostgreSQL via `sqlc`, stores them in `project:members:<project_id>` with a TTL, and authorizes the request

### Requirement: Project Plan Upgrade by Owner
The system SHALL allow a project `owner` to change the project's plan via `PATCH /v1/projects/{id}/plan` to any existing plan in `plans` and SHALL update the Redis plan cache for that project.

#### Scenario: Project owner upgrades plan to pro
- **WHEN** a user with role `owner` in project `{id}` sends `PATCH /v1/projects/{id}/plan` with `{"plan": "pro"}`
- **THEN** the system updates `projects.plan` to `pro` in PostgreSQL, updates the Redis plan cache for project `{id}`, and responds with `200 OK` and the updated project JSON

#### Scenario: Non-owner member attempts to change project plan
- **WHEN** a project member whose role is not `owner` sends `PATCH /v1/projects/{id}/plan`
- **THEN** the system rejects the request with `403 Forbidden` and does not change the project plan

#### Scenario: Unknown plan name
- **WHEN** a project `owner` sends `PATCH /v1/projects/{id}/plan` with a `plan` name that does not exist in `plans`
- **THEN** the system responds with `400 Bad Request`
