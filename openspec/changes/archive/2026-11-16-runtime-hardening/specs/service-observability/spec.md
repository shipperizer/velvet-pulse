# Spec Delta

## ADDED Requirements

### Requirement: HTTP Request Duration Histogram
The system SHALL record a Prometheus histogram of request duration for each endpoint, labeled by HTTP method, route, and status code.

#### Scenario: Request recorded
- **WHEN** a client sends a request to any endpoint
- **THEN** the system observes the request duration in the histogram with method, route, and status labels
