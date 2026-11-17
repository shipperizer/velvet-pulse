## ADDED Requirements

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
