# Spec Delta

## MODIFIED Requirements

### Requirement: Service Readiness Status Endpoint
The system SHALL expose `GET /status` that checks both PostgreSQL and Redis connectivity within a bounded timeout and returns the service readiness state as JSON.

#### Scenario: Dependencies are healthy
- **WHEN** a client sends `GET /status` and both PostgreSQL and Redis respond within the timeout
- **THEN** the system responds with `200 OK` and `{"status":"ok"}`

#### Scenario: PostgreSQL or Redis dependency is unreachable
- **WHEN** a client sends `GET /status` and either PostgreSQL or Redis fails or times out
- **THEN** the system responds with `503 Service Unavailable` and `{"status":"degraded"}`
