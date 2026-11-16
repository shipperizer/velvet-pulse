// internal/config/load_property_test.go
package config

import (
	"testing"
	"testing/quick"
)

func TestLoad_NoPanic_Quick(t *testing.T) {
	f := func(public, internal, redirect, clientID, clientSecret, cookieSecure, reqTimeout, redisTimeout, shutdown string) bool {
		env := map[string]string{
			"HYDRA_PUBLIC_URL":     public,
			"HYDRA_INTERNAL_URL":   internal,
			"OAUTH_REDIRECT_URL":   redirect,
			"OAUTH_CLIENT_ID":      clientID,
			"OAUTH_CLIENT_SECRET":  clientSecret,
			"COOKIE_SECURE":        cookieSecure,
			"REQUEST_TIMEOUT":      reqTimeout,
			"REDIS_TIMEOUT":        redisTimeout,
			"SHUTDOWN_TIMEOUT":     shutdown,
		}
		getenv := func(key string) string { return env[key] }
		_, _ = Load(getenv)
		return true
	}
	if err := quick.Check(f, nil); err != nil {
		t.Fatal(err)
	}
}
