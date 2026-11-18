## MODIFIED Requirements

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
