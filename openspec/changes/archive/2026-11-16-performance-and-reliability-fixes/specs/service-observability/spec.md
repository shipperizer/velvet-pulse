# Spec Delta

## MODIFIED Requirements

### Requirement: HTTP Request Duration Histogram
The system SHALL record a Prometheus histogram of request duration for each endpoint, labeled by HTTP method, matched route pattern (or `"unmatched"` when no route matches), and status code.

#### Scenario: Request recorded
- **WHEN** a client sends a request to any endpoint
- **THEN** the system observes the request duration in the histogram with method, route, and status labels

#### Scenario: Unmatched route recorded with bounded label
- **WHEN** a client sends a request to an unknown URL path that returns `404 Not Found`
- **THEN** the system observes the request duration with `route="unmatched"`
