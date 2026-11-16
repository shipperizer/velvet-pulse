# Spec Delta

## ADDED Requirements

### Requirement: Lazy User Provisioning
The system SHALL create or resolve a `users` row from the authenticated JWT `sub` claim on the first `/v1/*` request and inject the internal `user_id` into the request context.

#### Scenario: First request creates user
- **WHEN** an authenticated client sends a request with a JWT `sub` that does not exist in `users`
- **THEN** the system creates the row and stores `user_id` in the request context

#### Scenario: Repeat request resolves user
- **WHEN** an authenticated client sends a request with a JWT `sub` that already exists in `users`
- **THEN** the system resolves the existing `user_id` without creating a duplicate row
