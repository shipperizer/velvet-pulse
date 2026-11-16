package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jws"
	"github.com/lestrrat-go/jwx/v2/jwt"
	"go.uber.org/zap"
)

type subjectContextKey struct{}

// ContextWithSubject returns a copy of ctx carrying the authenticated subject.
func ContextWithSubject(ctx context.Context, subject string) context.Context {
	return context.WithValue(ctx, subjectContextKey{}, subject)
}

// SubjectFromContext extracts the authenticated subject from ctx.
func SubjectFromContext(ctx context.Context) (string, bool) {
	sub, ok := ctx.Value(subjectContextKey{}).(string)
	return sub, ok && sub != ""
}

// JWKSValidator validates RS256 Bearer JWTs against a cached JWKS endpoint.
type JWKSValidator struct {
	cache   *jwk.Cache
	jwksURL string
	issuer  string
	timeout time.Duration
}

// NewJWKSValidator creates a JWKSValidator whose background refresh is tied to ctx.
func NewJWKSValidator(ctx context.Context, jwksURL, issuer string, httpClient *http.Client, timeout time.Duration) (*JWKSValidator, error) {
	cache := jwk.NewCache(ctx)
	opts := []jwk.RegisterOption{
		jwk.WithMinRefreshInterval(time.Minute),
	}
	if httpClient != nil {
		opts = append(opts, jwk.WithHTTPClient(httpClient))
	}
	if err := cache.Register(jwksURL, opts...); err != nil {
		return nil, fmt.Errorf("failed to register jwks url: %v", err)
	}

	return &JWKSValidator{
		cache:   cache,
		jwksURL: jwksURL,
		issuer:  issuer,
		timeout: timeout,
	}, nil
}

// Validate verifies the RS256 signature, issuer, expiry, and subject claim of rawToken.
func (v *JWKSValidator) Validate(ctx context.Context, rawToken string) (string, error) {
	msg, err := jws.ParseString(rawToken)
	if err != nil {
		return "", fmt.Errorf("invalid jwt format: %v", err)
	}
	sigs := msg.Signatures()
	if len(sigs) != 1 || sigs[0].ProtectedHeaders().Algorithm() != jwa.RS256 {
		return "", errors.New("invalid jwt algorithm: must be RS256")
	}

	opCtx, cancel := context.WithTimeout(ctx, v.timeout)
	defer cancel()

	keySet, err := v.cache.Get(opCtx, v.jwksURL)
	if err != nil {
		return "", fmt.Errorf("failed to fetch jwks: %v", err)
	}

	tok, err := jwt.ParseString(
		rawToken,
		jwt.WithKeySet(keySet),
		jwt.WithIssuer(v.issuer),
		jwt.WithValidate(true),
	)
	if err != nil {
		return "", fmt.Errorf("invalid jwt: %v", err)
	}

	sub := tok.Subject()
	if sub == "" {
		return "", errors.New("invalid jwt: missing sub claim")
	}
	return sub, nil
}

// BearerAuth returns middleware that validates Authorization Bearer JWTs and injects the subject.
func BearerAuth(validator TokenValidator, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := extractBearerToken(r.Header.Get("Authorization"))
			if !ok {
				writeJSONError(w, http.StatusUnauthorized, "missing or malformed authorization header")
				return
			}

			sub, err := validator.Validate(r.Context(), token)
			if err != nil {
				if log != nil {
					log.Warn("bearer token validation failed", zap.Error(err))
				}
				writeJSONError(w, http.StatusUnauthorized, "unauthorized")
				return
			}

			next.ServeHTTP(w, r.WithContext(ContextWithSubject(r.Context(), sub)))
		})
	}
}

// Me returns the authenticated subject stored in the request context.
func Me(w http.ResponseWriter, r *http.Request) {
	sub, ok := SubjectFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sub": sub})
}

func extractBearerToken(header string) (string, bool) {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	token := strings.TrimSpace(parts[1])
	if token == "" {
		return "", false
	}
	return token, true
}
