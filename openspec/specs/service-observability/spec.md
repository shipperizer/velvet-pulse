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

### Requirement: Structured JSON Logging Level
The system SHALL emit structured JSON logs using `go.uber.org/zap` and SHALL configure the minimum log level from the `LOG_LEVEL` environment variable (defaulting to `info`).

#### Scenario: Default info JSON logging
- **WHEN** the API server starts without `LOG_LEVEL` set
- **THEN** the logger emits JSON-formatted log lines at `info` level

#### Scenario: Custom log level configured
- **WHEN** the API server starts with `LOG_LEVEL=debug`
- **THEN** the logger emits JSON-formatted log lines at `debug` level

#### Scenario: Invalid log level rejected at startup
- **WHEN** the API server starts with an invalid `LOG_LEVEL` value
- **THEN** configuration validation fails and the server exits with a non-zero status

### Requirement: Environment Configuration Parsing
The system SHALL load and validate environment configuration using `github.com/kelseyhightower/envconfig` with explicit defaults and URL/range validation.

#### Scenario: Valid environment configuration loaded
- **WHEN** `config.Load` runs with valid environment variables or defaults
- **THEN** `envconfig` populates the `Config` struct and validation succeeds
