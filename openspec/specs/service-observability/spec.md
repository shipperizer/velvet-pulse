# service-observability Specification

## Purpose

Exposes HTTP readiness and Prometheus metrics endpoints so operators and orchestrators can monitor service health and Go runtime performance.

## Requirements

### Requirement: Service Readiness Status Endpoint
The system SHALL expose `GET /status` that checks both PostgreSQL and Redis connectivity within a bounded timeout and returns the service readiness state as JSON.

#### Scenario: Dependencies are healthy
- **WHEN** a client sends `GET /status` and both PostgreSQL and Redis respond within the timeout
- **THEN** the system responds with `200 OK` and `{"status":"ok"}`

#### Scenario: Redis dependency is unreachable
- **WHEN** a client sends `GET /status` and Redis fails or times out on `PING`
- **THEN** the system responds with `503 Service Unavailable` and `{"status":"degraded"}`

#### Scenario: PostgreSQL dependency is unreachable
- **WHEN** a client sends `GET /status` and PostgreSQL fails or times out on ping
- **THEN** the system responds with `503 Service Unavailable` and `{"status":"degraded"}`

### Requirement: Prometheus Metrics Endpoint
The system SHALL expose `GET /metrics` with default Go runtime and process collectors registered in an isolated Prometheus registry.

#### Scenario: Scrape Prometheus metrics
- **WHEN** a Prometheus scraper sends `GET /metrics`
- **THEN** the system responds with `200 OK` in Prometheus text exposition format containing `go_*` and `process_*` metrics

### Requirement: Service Version Endpoint
The system SHALL expose an unauthenticated `GET /version` endpoint that returns the running service version as JSON.

#### Scenario: Query service version
- **WHEN** a client sends `GET /version`
- **THEN** the system responds with `200 OK`, `Content-Type: application/json`, and `{"version":"<version>"}`

### Requirement: HTTP Request Duration Histogram
The system SHALL record a Prometheus histogram of request duration for each endpoint, labeled by HTTP method, matched route pattern (or `"unmatched"` when no route matches), and status code.

#### Scenario: Request recorded
- **WHEN** a client sends a request to any endpoint
- **THEN** the system observes the request duration in the histogram with method, route, and status labels

#### Scenario: Unmatched route recorded with bounded label
- **WHEN** a client sends a request to an unknown URL path that returns `404 Not Found`
- **THEN** the system observes the request duration with `route="unmatched"`
