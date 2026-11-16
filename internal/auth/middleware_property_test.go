// internal/auth/middleware_property_test.go
package auth

import (
	"context"
	"strings"
	"testing"
	"testing/quick"
)

func TestExtractBearerToken_Quick(t *testing.T) {
	f := func(token string) bool {
		if token == "" {
			return true
		}
		header := "Bearer " + token
		got, ok := extractBearerToken(header)
		if !ok || got != token {
			return false
		}
		got2, ok2 := extractBearerToken("  " + header + "  ")
		return ok2 && got2 == token
	}
	if err := quick.Check(f, nil); err != nil {
		t.Fatal(err)
	}
}

func TestExtractBearerToken_Invalid_Quick(t *testing.T) {
	f := func(header string) bool {
		if strings.HasPrefix(strings.TrimSpace(header), "Bearer ") {
			return true
		}
		_, ok := extractBearerToken(header)
		return !ok
	}
	if err := quick.Check(f, nil); err != nil {
		t.Fatal(err)
	}
}

func TestContextSubject_RoundTrip_Quick(t *testing.T) {
	f := func(sub string) bool {
		if sub == "" {
			return true
		}
		ctx := ContextWithSubject(context.Background(), sub)
		got, ok := SubjectFromContext(ctx)
		if !ok || got != sub {
			return false
		}
		_, ok2 := SubjectFromContext(context.Background())
		return !ok2
	}
	if err := quick.Check(f, nil); err != nil {
		t.Fatal(err)
	}
}
