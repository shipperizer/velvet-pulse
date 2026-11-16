# Spec Delta

## MODIFIED Requirements

### Requirement: Lazy User Provisioning
The system SHALL resolve `user_id` from the authenticated JWT `sub` claim using a Redis cache (`user:sub:<sub>`) and read-first PostgreSQL lookup (`ON CONFLICT (sub) DO NOTHING`), and SHALL inject the `user_id` UUID into the request context before executing `/v1/*` handlers.

#### Scenario: First request from an authenticated subject
- **WHEN** an authenticated client sends a request with a valid JWT `sub` that does not exist in `users`
- **THEN** the system creates a `users` row for that `sub`, caches `user:sub:<sub>` in Redis, and stores the returned `user_id` UUID in the request context

#### Scenario: Repeat request from an existing subject
- **WHEN** an authenticated client sends a request with a JWT `sub` that already exists in `users`
- **THEN** the system resolves the existing `user_id` UUID from Redis or PostgreSQL `SELECT` without updating the `users` row and stores `user_id` in the request context
