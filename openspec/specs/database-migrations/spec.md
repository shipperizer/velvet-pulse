# database-migrations Specification

## Purpose

Runs database schema migrations as an explicit command before application startup.

## Requirements

### Requirement: Separate Migration Command
The system SHALL provide a command that acquires a PostgreSQL advisory lock, applies only unapplied migrations recorded in `schema_migrations`, and exits.

#### Scenario: Migrations applied
- **WHEN** an operator runs the migration command
- **THEN** the system applies all pending migrations, records each filename in `schema_migrations`, and exits with status 0

#### Scenario: Migration failure
- **WHEN** a migration fails
- **THEN** the system rolls back the transaction, exits with a non-zero status, and does not start the API
