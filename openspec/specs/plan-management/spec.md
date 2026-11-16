# plan-management Specification

## Purpose

Manages plan tier definitions in PostgreSQL, CLI commands to create and list plan tiers, and the HTTP API endpoint that returns available plan tiers.

## Requirements

### Requirement: Default Plan Tiers
The system SHALL store `free` (`5` running sandboxes, `300` project requests per minute, `60` user requests per minute) and `pro` (`50` running sandboxes, `10000` project requests per minute, `10000` user requests per minute) in the `plans` table during schema migration.

#### Scenario: Migration seeds default plans
- **WHEN** the system runs database migrations on an empty or existing database
- **THEN** the `plans` table contains the `free` and `pro` rows with their quota and rate-limit values

### Requirement: Create Plan Tier via CLI
The system SHALL provide a CLI command (`plan create`) that inserts or updates a plan tier in PostgreSQL with a positive sandbox limit, project rate limit, and user rate limit.

#### Scenario: Create a custom plan tier
- **WHEN** an operator runs `plan create enterprise --max-sandboxes 200 --project-rate-limit 50000 --user-rate-limit 20000`
- **THEN** the system stores the `enterprise` plan in `plans` and prints the plan summary

#### Scenario: Reject non-positive plan limits
- **WHEN** an operator runs `plan create` with a zero or negative limit
- **THEN** the system exits with an error and does not write to PostgreSQL

### Requirement: List Plan Tiers via CLI and API
The system SHALL list all configured plan tiers via `plan list` in the CLI and via `GET /v1/plans` in the HTTP API.

#### Scenario: Authenticated client lists plans via API
- **WHEN** an authenticated client sends `GET /v1/plans`
- **THEN** the system responds with `200 OK` and a JSON list of all plans with `name`, `max_running_sandboxes`, `project_rate_limit_per_min`, and `user_rate_limit_per_min`

#### Scenario: Operator lists plans via CLI
- **WHEN** an operator runs `plan list`
- **THEN** the system prints one line per plan with its name and limits
