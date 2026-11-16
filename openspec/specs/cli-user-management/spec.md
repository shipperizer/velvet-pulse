# cli-user-management Specification

## Purpose
Provides command-line tools to create and manage users outside the OAuth2 browser flow.

## Requirements

### Requirement: Create User via CLI
The system SHALL provide a CLI command that creates a user record for a given email subject and stores it in PostgreSQL.

#### Scenario: Create a new user
- **WHEN** an operator runs the user create command with a valid email
- **THEN** the system inserts a row into `users` and prints the new `user_id`

#### Scenario: Create a duplicate user
- **WHEN** an operator runs the user create command for an email that already exists
- **THEN** the system reports the existing `user_id` and does not create a duplicate row

### Requirement: List Users via CLI
The system SHALL provide a CLI command that lists all users with their `user_id` and `sub`.

#### Scenario: List users
- **WHEN** an operator runs the user list command
- **THEN** the system prints one line per user with `user_id` and `sub`

### Requirement: Development Token Issuance
The system SHALL provide a development-only CLI command that issues a signed JWT for a given subject.

#### Scenario: Issue a development token
- **WHEN** an operator runs the token issue command with a subject
- **THEN** the system prints a JWT whose `sub` claim equals the requested subject

#### Scenario: Production guard
- **WHEN** the token issue command runs with production configuration
- **THEN** the system refuses to issue a token and exits with an error
