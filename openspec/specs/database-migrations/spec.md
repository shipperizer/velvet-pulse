# database-migrations Specification

## Purpose

Runs database schema migrations as an explicit command before application startup.

## Requirements

### Requirement: Separate Migration Command
The system SHALL provide a command that applies pending PostgreSQL migrations and exits.

#### Scenario: Migrations applied
- **WHEN** an operator runs the migration command
- **THEN** the system applies all pending migrations and exits with status 0

#### Scenario: Migration failure
- **WHEN** a migration fails
- **THEN** the system exits with a non-zero status and does not start the API
