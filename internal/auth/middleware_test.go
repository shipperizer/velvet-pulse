package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
)

func TestBearerAuthMiddleware(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}
	otherPrivKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate secondary RSA key: %v", err)
	}

	jwkKey, err := jwk.FromRaw(privKey.PublicKey)
	if err != nil {
		t.Fatalf("failed to build JWK: %v", err)
	}
	_ = jwkKey.Set(jwk.KeyIDKey, "test-kid-1")
	_ = jwkKey.Set(jwk.AlgorithmKey, jwa.RS256)
	_ = jwkKey.Set(jwk.KeyUsageKey, jwk.ForSignature)

	keySet := jwk.NewSet()
	_ = keySet.AddKey(jwkKey)

	jwksServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(keySet)
	}))
	defer jwksServer.Close()

	const issuer = "http://localhost:4444"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	validator, err := NewJWKSValidator(ctx, jwksServer.URL, issuer, jwksServer.Client(), 2*time.Second)
	if err != nil {
		t.Fatalf("NewJWKSValidator failed: %v", err)
	}

	signRS256 := func(key *rsa.PrivateKey, iss, sub string, exp time.Time) string {
		tok, err := jwt.NewBuilder().
			Issuer(iss).
			Subject(sub).
			IssuedAt(time.Now().Add(-time.Minute)).
			Expiration(exp).
			Build()
		if err != nil {
			t.Fatalf("failed to build jwt: %v", err)
		}
		signingKey, err := jwk.FromRaw(key)
		if err != nil {
			t.Fatalf("failed to wrap signing key: %v", err)
		}
		_ = signingKey.Set(jwk.KeyIDKey, "test-kid-1")

		signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256, signingKey))
		if err != nil {
			t.Fatalf("failed to sign jwt: %v", err)
		}
		return string(signed)
	}

	signHS256 := func(iss, sub string) string {
		tok, err := jwt.NewBuilder().
			Issuer(iss).
			Subject(sub).
			IssuedAt(time.Now().Add(-time.Minute)).
			Expiration(time.Now().Add(time.Hour)).
			Build()
		if err != nil {
			t.Fatalf("failed to build jwt: %v", err)
		}
		signed, err := jwt.Sign(tok, jwt.WithKey(jwa.HS256, []byte("shared-secret")))
		if err != nil {
			t.Fatalf("failed to sign hs256 jwt: %v", err)
		}
		return string(signed)
	}

	tests := []struct {
		name       string
		authHeader string
		wantCode   int
		wantSub    string
	}{
		{
			name:       "valid RS256 token",
			authHeader: "Bearer " + signRS256(privKey, issuer, "user-123", time.Now().Add(time.Hour)),
			wantCode:   http.StatusOK,
			wantSub:    "user-123",
		},
		{
			name:       "missing authorization header",
			authHeader: "",
			wantCode:   http.StatusUnauthorized,
		},
		{
			name:       "malformed authorization header",
			authHeader: "Basic dXNlcjpwYXNz",
			wantCode:   http.StatusUnauthorized,
		},
		{
			name:       "expired token",
			authHeader: "Bearer " + signRS256(privKey, issuer, "user-123", time.Now().Add(-time.Minute)),
			wantCode:   http.StatusUnauthorized,
		},
		{
			name:       "wrong issuer",
			authHeader: "Bearer " + signRS256(privKey, "http://evil.example", "user-123", time.Now().Add(time.Hour)),
			wantCode:   http.StatusUnauthorized,
		},
		{
			name:       "wrong signing key",
			authHeader: "Bearer " + signRS256(otherPrivKey, issuer, "user-123", time.Now().Add(time.Hour)),
			wantCode:   http.StatusUnauthorized,
		},
		{
			name:       "wrong algorithm HS256",
			authHeader: "Bearer " + signHS256(issuer, "user-123"),
			wantCode:   http.StatusUnauthorized,
		},
		{
			name:       "missing sub claim",
			authHeader: "Bearer " + signRS256(privKey, issuer, "", time.Now().Add(time.Hour)),
			wantCode:   http.StatusUnauthorized,
		},
	}

	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := BearerAuth(validator, discardLog)(http.HandlerFunc(Me))

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantCode, rec.Body.String())
			}

			if tc.wantCode == http.StatusOK {
				var body map[string]string
				if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}
				if body["sub"] != tc.wantSub {
					t.Errorf("sub = %q, want %q", body["sub"], tc.wantSub)
				}
			}
		})
	}
}
