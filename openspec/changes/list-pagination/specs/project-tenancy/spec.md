## MODIFIED Requirements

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
