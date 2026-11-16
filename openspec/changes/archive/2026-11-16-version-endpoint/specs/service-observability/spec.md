# Spec Delta

## ADDED Requirements

### Requirement: Service Version Endpoint
The system SHALL expose an unauthenticated `GET /version` endpoint that returns the running service version as JSON.

#### Scenario: Query service version
- **WHEN** a client sends `GET /version`
- **THEN** the system responds with `200 OK`, `Content-Type: application/json`, and `{"version":"<version>"}`
