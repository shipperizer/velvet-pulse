# Spec Delta

## MODIFIED Requirements

### Requirement: Per-User and Per-Endpoint Sliding-Window Rate Limit
The system SHALL enforce a configurable 60-second sliding-window rate limit per authenticated `user_id` and route pattern using two 1-minute Redis counter buckets and Go time-weighted calculation.

#### Scenario: User request within endpoint rate limit
- **WHEN** an authenticated user sends a request to `/v1/*` and the weighted 60-second count for `user_id` and route is within the configured limit
- **THEN** the system sets `X-RateLimit-Limit` and `X-RateLimit-Remaining` headers and forwards the request

#### Scenario: User exceeds endpoint rate limit
- **WHEN** an authenticated user sends a request to `/v1/*` and the weighted 60-second count for `user_id` and route exceeds the configured limit
- **THEN** the system rejects the request with `429 Too Many Requests`, sets `X-RateLimit-Limit`, `X-RateLimit-Remaining: 0`, and `Retry-After` headers, and returns a JSON rate-limit error

#### Scenario: Configured limit enforced
- **WHEN** an operator sets the user rate limit and a client exceeds it
- **THEN** the system rejects the request with `429 Too Many Requests`
