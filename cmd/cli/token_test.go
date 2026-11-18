package main

import (
	"strings"
	"testing"

	"github.com/lestrrat-go/jwx/v2/jwt"
)

func TestTokenIssueCommand(t *testing.T) {
	out, _, err := runCLICmd(nil, nil, "token", "issue", "--dev", "--subject", "alice@example.com")
	if err != nil {
		t.Fatalf("token issue failed: %v", err)
	}

	raw := strings.TrimSpace(out)
	if raw == "" {
		t.Fatalf("expected non-empty jwt output")
	}

	tok, err := jwt.ParseString(raw, jwt.WithVerify(false), jwt.WithValidate(true))
	if err != nil {
		t.Fatalf("failed to parse issued jwt: %v", err)
	}
	if tok.Subject() != "alice@example.com" {
		t.Fatalf("expected sub %q, got %q", "alice@example.com", tok.Subject())
	}
	if tok.Issuer() != "http://localhost:4444" {
		t.Fatalf("expected default issuer %q, got %q", "http://localhost:4444", tok.Issuer())
	}
}

func TestTokenIssueProductionGuardAndValidation(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		args []string
	}{
		{
			name: "refuses without --dev flag",
			args: []string{"token", "issue", "--subject", "alice@example.com"},
		},
		{
			name: "refuses when APP_ENV is production",
			env:  map[string]string{"APP_ENV": "production"},
			args: []string{"token", "issue", "--dev", "--subject", "alice@example.com"},
		},
		{
			name: "refuses when ENV is prod",
			env:  map[string]string{"ENV": "prod"},
			args: []string{"token", "issue", "--dev", "--subject", "alice@example.com"},
		},
		{
			name: "refuses when GO_ENV is production",
			env:  map[string]string{"GO_ENV": "PRODUCTION"},
			args: []string{"token", "issue", "--dev", "--subject", "alice@example.com"},
		},
		{
			name: "refuses when COOKIE_SECURE is true",
			env:  map[string]string{"COOKIE_SECURE": "true"},
			args: []string{"token", "issue", "--dev", "--subject", "alice@example.com"},
		},
		{
			name: "refuses empty subject",
			args: []string{"token", "issue", "--dev", "--subject", "  "},
		},
		{
			name: "refuses missing subject",
			args: []string{"token", "issue", "--dev"},
		},
		{
			name: "refuses non-positive ttl",
			args: []string{"token", "issue", "--dev", "--subject", "alice@example.com", "--ttl", "0s"},
		},
		{
			name: "refuses unexpected positional arg",
			args: []string{"token", "issue", "--dev", "--subject", "alice@example.com", "extra"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			getenv := func(k string) string {
				if tc.env == nil {
					return ""
				}
				return tc.env[k]
			}
			out, _, err := runCLICmd(nil, getenv, tc.args...)
			if err == nil {
				t.Fatalf("expected error, got nil (output=%q)", out)
			}
			if strings.TrimSpace(out) != "" {
				t.Fatalf("expected no stdout on refusal, got %q", out)
			}
		})
	}
}
