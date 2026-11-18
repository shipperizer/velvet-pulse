# sandbox-lifecycle Specification

## Purpose

Controls sandbox creation, listing, stopping, and concurrent running sandbox plan quotas inside a project.

## Requirements

### Requirement: Sandbox Creation with Plan Quota Enforcement
The system SHALL create a `running` sandbox record with a time-ordered UUIDv7 identifier inside a project on `POST /v1/projects/{id}/sandboxes` only when the caller is a project member and the project has fewer `running` sandboxes than its plan limit in `plans` (or an explicit operator environment override).

#### Scenario: Project member creates a sandbox within quota
- **WHEN** a member of project `{id}` sends `POST /v1/projects/{id}/sandboxes` and the project's `running` sandbox count is below the plan quota
- **THEN** the system inserts a sandbox with a UUIDv7 ID and status `running` via `sqlc` and responds with `201 Created` and the sandbox JSON

#### Scenario: Project exceeds concurrent running sandbox quota
- **WHEN** a member of project `{id}` sends `POST /v1/projects/{id}/sandboxes` and the project's `running` sandbox count equals or exceeds the plan quota
- **THEN** the system rejects the request with `429 Too Many Requests` and a JSON error message stating that the project sandbox quota is reached

#### Scenario: Non-member attempts to create a sandbox
- **WHEN** a user who is not a member of project `{id}` sends `POST /v1/projects/{id}/sandboxes`
- **THEN** the system rejects the request with `403 Forbidden`

#### Scenario: Configured quota enforced
- **WHEN** an operator sets a plan quota and a project reaches it
- **THEN** the system rejects further creation with `429 Too Many Requests`

### Requirement: Project Sandbox Listing
The system SHALL list sandboxes belonging to project `{id}` on `GET /v1/projects/{id}/sandboxes` only for members of that project. The endpoint SHALL accept optional `cursor` (sandbox UUID) and `limit` (integer from `1` to `100`, default `50`) query parameters, fetch `limit + 1` rows ordered by `created_at DESC, id DESC`, and include `next_cursor` only when more than `limit` rows match.

#### Scenario: Member lists project sandboxes
- **WHEN** a member of project `{id}` sends `GET /v1/projects/{id}/sandboxes`
- **THEN** the system queries PostgreSQL via `sqlc` with `project_id` and `user_id` membership filtering and responds with `200 OK` and the project's sandboxes

#### Scenario: Non-member attempts to list project sandboxes
- **WHEN** a user who is not a member of project `{id}` sends `GET /v1/projects/{id}/sandboxes`
- **THEN** the system rejects the request with `403 Forbidden`

#### Scenario: Sandbox list omits next_cursor when remaining items fit in limit
- **WHEN** a member of project `{id}` with `2` sandboxes sends `GET /v1/projects/{id}/sandboxes?limit=2`
- **THEN** the system queries `limit + 1` rows (`3`), receives `2` rows, returns those `2` sandboxes, and omits `next_cursor`

### Requirement: Sandbox Termination
The system SHALL transition a sandbox to status `stopped` and set `stopped_at` on `DELETE /v1/sandboxes/{id}` only when the caller is a member of the project that owns the sandbox.

#### Scenario: Member stops a running sandbox
- **WHEN** a member of the owning project sends `DELETE /v1/sandboxes/{id}`
- **THEN** the system updates the sandbox status to `stopped` and sets `stopped_at` via a `sqlc` query scoped by `user_id` membership, and responds with `200 OK` and the updated sandbox JSON

#### Scenario: Non-member attempts to stop a sandbox or sandbox does not exist
- **WHEN** a user who is not a member of the owning project sends `DELETE /v1/sandboxes/{id}` or the sandbox `{id}` does not exist
- **THEN** the system responds with `404 Not Found`
