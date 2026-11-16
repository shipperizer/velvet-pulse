package auth

import (
	"context"
	"time"

	"golang.org/x/oauth2"
)

//go:generate mockgen -source=interfaces.go -destination=mock_auth_test.go -package=auth

// StateStore persists and atomically consumes one-time OAuth2 CSRF state tokens.
type StateStore interface {
	Save(ctx context.Context, state string, ttl time.Duration) error
	Consume(ctx context.Context, state string) (bool, error)
}

// TokenExchanger builds OAuth2 authorization URLs and exchanges authorization codes for tokens.
type TokenExchanger interface {
	AuthCodeURL(state string) string
	Exchange(ctx context.Context, code string) (*oauth2.Token, error)
}

// TokenValidator validates a raw Bearer JWT and returns its subject ("sub") claim.
type TokenValidator interface {
	Validate(ctx context.Context, rawToken string) (string, error)
}
