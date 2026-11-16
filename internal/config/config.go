package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration for the API server.
type Config struct {
	ListenAddr        string
	RedisAddr         string
	RedisPassword     string
	HydraPublicURL    string
	HydraInternalURL  string
	OAuthClientID     string
	OAuthClientSecret string
	OAuthRedirectURL  string
	CookieSecure      bool
	RequestTimeout    time.Duration
	RedisTimeout      time.Duration
	ShutdownTimeout   time.Duration
}

// LoadFromEnv reads server configuration from process environment variables.
func LoadFromEnv() (Config, error) {
	return Load(os.Getenv)
}

// Load reads and validates server configuration using the provided lookup function.
func Load(getenv func(string) string) (Config, error) {
	hydraPublic := getOrDefault(getenv, "HYDRA_PUBLIC_URL", "http://localhost:4444")
	hydraInternal := getOrDefault(getenv, "HYDRA_INTERNAL_URL", hydraPublic)

	cfg := Config{
		ListenAddr:        getOrDefault(getenv, "API_ADDR", ":8080"),
		RedisAddr:         getOrDefault(getenv, "REDIS_ADDR", "localhost:6379"),
		RedisPassword:     getenv("REDIS_PASSWORD"),
		HydraPublicURL:    strings.TrimRight(hydraPublic, "/"),
		HydraInternalURL:  strings.TrimRight(hydraInternal, "/"),
		OAuthClientID:     getOrDefault(getenv, "OAUTH_CLIENT_ID", "e2b-assignment"),
		OAuthClientSecret: getOrDefault(getenv, "OAUTH_CLIENT_SECRET", "e2b-assignment-secret"),
		OAuthRedirectURL:  getOrDefault(getenv, "OAUTH_REDIRECT_URL", "http://localhost:8080/auth/callback"),
	}

	var err error
	if cfg.CookieSecure, err = parseBool(getenv, "COOKIE_SECURE", false); err != nil {
		return Config{}, err
	}
	if cfg.RequestTimeout, err = parseDuration(getenv, "REQUEST_TIMEOUT", 5*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.RedisTimeout, err = parseDuration(getenv, "REDIS_TIMEOUT", 2*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.ShutdownTimeout, err = parseDuration(getenv, "SHUTDOWN_TIMEOUT", 10*time.Second); err != nil {
		return Config{}, err
	}

	if err := validateURL("HYDRA_PUBLIC_URL", cfg.HydraPublicURL); err != nil {
		return Config{}, err
	}
	if err := validateURL("HYDRA_INTERNAL_URL", cfg.HydraInternalURL); err != nil {
		return Config{}, err
	}
	if err := validateURL("OAUTH_REDIRECT_URL", cfg.OAuthRedirectURL); err != nil {
		return Config{}, err
	}
	if cfg.OAuthClientID == "" || cfg.OAuthClientSecret == "" {
		return Config{}, fmt.Errorf("invalid oauth client credentials: client id and secret must be non-empty")
	}

	return cfg, nil
}

func getOrDefault(getenv func(string) string, key, fallback string) string {
	if v := strings.TrimSpace(getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseBool(getenv func(string) string, key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("invalid %s: %v", key, err)
	}
	return v, nil
}

func parseDuration(getenv func(string) string, key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid %s: must be a positive duration", key)
	}
	return d, nil
}

func validateURL(key, raw string) error {
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("invalid %s: must be a valid absolute URL", key)
	}
	return nil
}
