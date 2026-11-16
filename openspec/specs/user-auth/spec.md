# user-auth Specification

## Purpose

Authenticates users through the OAuth2 authorization-code flow and validates Bearer RS256 JWT access tokens on protected API endpoints.

## Requirements

### Requirement: OAuth2 Login Initiation
The system SHALL generate a cryptographically random `state` token on `GET /auth/login`, store the `state` in Redis with a 5-minute TTL, set an `HttpOnly` `SameSite=Lax` cookie named `oauth_state`, and return an HTTP 302 redirect to the OAuth2 authorization endpoint.

#### Scenario: User starts OAuth2 login
- **WHEN** a client sends `GET /auth/login`
- **THEN** the system stores the generated `state` in Redis with a 300-second TTL, sets the `oauth_state` cookie, and responds with `302 Found` pointing to the Ory Hydra `/oauth2/auth` URL with `client_id`, `redirect_uri`, `response_type=code`, `scope=openid offline`, and `state`

#### Scenario: Redis store fails during login
- **WHEN** a client sends `GET /auth/login` and Redis is unreachable
- **THEN** the system responds with `500 Internal Server Error` and does not redirect the client

### Requirement: OAuth2 Callback State Verification
The system SHALL verify on `GET /auth/callback` that the query `state` parameter matches the `oauth_state` cookie and exists in Redis, and the system MUST delete the `state` key from Redis atomically on first use.

#### Scenario: Missing or mismatched state cookie
- **WHEN** a client sends `GET /auth/callback` with a missing `oauth_state` cookie or a `state` query value that does not match the cookie
- **THEN** the system responds with `400 Bad Request`

#### Scenario: Expired or replayed state in Redis
- **WHEN** a client sends `GET /auth/callback` with a `state` value that does not exist in Redis
- **THEN** the system responds with `400 Bad Request`

### Requirement: OAuth2 Code Exchange
The system SHALL exchange a valid authorization `code` at the OAuth2 token endpoint on `GET /auth/callback`, clear the `oauth_state` cookie, and return the issued token set as JSON.

#### Scenario: Valid authorization code exchange
- **WHEN** a client sends `GET /auth/callback` with a valid `state` and authorization `code`
- **THEN** the system clears the `oauth_state` cookie and responds with `200 OK` and a JSON body containing `access_token`, `refresh_token`, `token_type`, and `expires_in`

#### Scenario: Upstream token exchange failure
- **WHEN** the OAuth2 provider rejects the authorization `code` during `GET /auth/callback`
- **THEN** the system responds with `401 Unauthorized`

### Requirement: Bearer RS256 JWT Authentication Middleware
The system SHALL validate the `Authorization: Bearer <token>` header on protected endpoints against the OAuth2 provider JWKS endpoint, enforce the `RS256` signature algorithm, verify `iss`, `exp`, `nbf`, and non-empty `sub` claims, and store the `sub` claim in the request context.

#### Scenario: Valid RS256 Bearer token
- **WHEN** a client sends a request to a protected endpoint (`GET /auth/me`) with a valid RS256 Bearer JWT
- **THEN** the system injects the `sub` claim into the request context and forwards the request to the handler, which returns `200 OK` with `{"sub": "<subject>"}`

#### Scenario: Missing or malformed Authorization header
- **WHEN** a client sends a request to a protected endpoint without an `Authorization: Bearer <token>` header
- **THEN** the system rejects the request with `401 Unauthorized`

#### Scenario: Invalid signature, wrong algorithm, or expired token
- **WHEN** a client sends a request to a protected endpoint with an expired JWT, an invalid signature, an unverified issuer, or a non-RS256 algorithm
- **THEN** the system rejects the request with `401 Unauthorized`

### Requirement: Lazy User Provisioning
The system SHALL create or resolve a `users` row from the authenticated JWT `sub` claim on the first `/v1/*` request and inject the internal `user_id` into the request context.

#### Scenario: First request creates user
- **WHEN** an authenticated client sends a request with a JWT `sub` that does not exist in `users`
- **THEN** the system creates the row and stores `user_id` in the request context

#### Scenario: Repeat request resolves user
- **WHEN** an authenticated client sends a request with a JWT `sub` that already exists in `users`
- **THEN** the system resolves the existing `user_id` without creating a duplicate row
