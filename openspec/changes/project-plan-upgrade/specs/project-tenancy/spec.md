# Spec Delta

## ADDED Requirements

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
