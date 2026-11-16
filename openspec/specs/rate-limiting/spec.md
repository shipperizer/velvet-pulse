# rate-limiting Specification

## Purpose

Protects the API from runaway agent loops using a Redis 2-bucket sliding-window rate limiter per project and per user/endpoint without Lua scripts.

## Requirements

### Requirement: Per-User and Per-Endpoint Sliding-Window Rate Limit
The system SHALL enforce a configurable 60-second sliding-window rate limit per authenticated `user_id` and route pattern using two 1-minute Redis counter buckets (`INCR`, `EXPIRE`, `GET`) and Go time-weighted calculation.

#### Scenario: User request within endpoint rate limit
- **WHEN** an authenticated user sends a request to `/v1/*` and the weighted 60-second count for `user_id` and route is within the configured limit
- **THEN** the system sets `X-RateLimit-Limit` and `X-RateLimit-Remaining` headers and forwards the request

#### Scenario: User exceeds endpoint rate limit
- **WHEN** an authenticated user sends a request to `/v1/*` and the weighted 60-second count for `user_id` and route exceeds the configured limit
- **THEN** the system rejects the request with `429 Too Many Requests`, sets `X-RateLimit-Limit`, `X-RateLimit-Remaining: 0`, and `Retry-After` headers, and returns a JSON rate-limit error

#### Scenario: Configured limit enforced
- **WHEN** an operator sets the user rate limit and a client exceeds it
- **THEN** the system rejects the request with `429 Too Many Requests`

### Requirement: Per-Project Sliding-Window Rate Limit
The system SHALL enforce a 60-second sliding-window rate limit across all members of a project on `/v1/projects/{id}/*` routes using the project plan's `project_rate_limit_per_min` and two 1-minute Redis counter buckets.

#### Scenario: Project traffic exceeds project rate limit
- **WHEN** members of project `{id}` send requests to `/v1/projects/{id}/*` whose combined weighted 60-second count exceeds the project plan's `project_rate_limit_per_min`
- **THEN** the system rejects the request with `429 Too Many Requests`, sets `Retry-After` and `X-RateLimit-*` headers, and returns a JSON rate-limit error

#### Scenario: Pro project allows up to 10000 requests per minute
- **WHEN** a project has plan `pro` (`project_rate_limit_per_min = 10000`, `user_rate_limit_per_min = 10000`) and members send up to `10000` requests per minute to `/v1/projects/{id}/*`
- **THEN** the system forwards the requests within the `10000` per-minute limit

### Requirement: Plan-Scoped User Rate Limit on Project Routes
The system SHALL enforce the project plan's `user_rate_limit_per_min` for each authenticated user on `/v1/projects/{id}/*` routes instead of the default global user limit.

#### Scenario: Single user on pro project sends high-throughput traffic
- **WHEN** an authenticated member of a `pro` project sends requests to `/v1/projects/{id}/*` within `user_rate_limit_per_min` (`10000`)
- **THEN** the system allows the requests even when the count exceeds the default `free` user limit (`60`)
