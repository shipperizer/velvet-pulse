package config

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kelseyhightower/envconfig"
	"go.uber.org/zap/zapcore"
)

type optionalInt32 int32

func (o *optionalInt32) Decode(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		*o = 0
		return nil
	}
	v, err := strconv.ParseInt(trimmed, 10, 32)
	if err != nil {
		return err
	}
	*o = optionalInt32(v)
	return nil
}

// Config holds runtime configuration for the API server.
type Config struct {
	ListenAddr        string           `envconfig:"API_ADDR" default:":8080"`
	DatabaseURL       string           `envconfig:"DATABASE_URL" default:"postgres://sandbox:sandbox@localhost:5432/sandbox?sslmode=disable"`
	RedisAddr         string           `envconfig:"REDIS_ADDR" default:"localhost:6379"`
	RedisPassword     string           `envconfig:"REDIS_PASSWORD"`
	HydraPublicURL    string           `envconfig:"HYDRA_PUBLIC_URL" default:"http://localhost:4444"`
	HydraInternalURL  string           `envconfig:"HYDRA_INTERNAL_URL"`
	OAuthClientID     string           `envconfig:"OAUTH_CLIENT_ID" default:"sandbox-client"`
	OAuthClientSecret string           `envconfig:"OAUTH_CLIENT_SECRET" default:"sandbox-client-secret"`
	OAuthRedirectURL  string           `envconfig:"OAUTH_REDIRECT_URL" default:"http://localhost:8080/auth/callback"`
	CookieSecure      bool             `envconfig:"COOKIE_SECURE" default:"false"`
	LogLevel          string           `envconfig:"LOG_LEVEL" default:"info"`
	RequestTimeout    time.Duration    `envconfig:"REQUEST_TIMEOUT" default:"5s"`
	RedisTimeout      time.Duration    `envconfig:"REDIS_TIMEOUT" default:"2s"`
	DBTimeout         time.Duration    `envconfig:"DB_TIMEOUT" default:"3s"`
	ShutdownTimeout   time.Duration    `envconfig:"SHUTDOWN_TIMEOUT" default:"10s"`
	UserRateLimit     int64            `envconfig:"RATE_LIMIT_USER_PER_MIN" default:"60"`
	ProjectRateLimit  int64            `envconfig:"RATE_LIMIT_PROJECT_PER_MIN" default:"300"`
	PlanQuotaFree     optionalInt32    `envconfig:"PLAN_QUOTA_FREE" default:"0"`
	PlanQuotaPro      optionalInt32    `envconfig:"PLAN_QUOTA_PRO" default:"0"`
	PlanQuotas        map[string]int32 `ignored:"true"`
}

// LoadFromEnv reads and validates server configuration from process environment variables via envconfig.
func LoadFromEnv() (Config, error) {
	var cfg Config
	if err := envconfig.Process("", &cfg); err != nil {
		return Config{}, fmt.Errorf("failed to parse environment configuration: %v", err)
	}

	cfg.HydraPublicURL = strings.TrimRight(strings.TrimSpace(cfg.HydraPublicURL), "/")
	if strings.TrimSpace(cfg.HydraInternalURL) == "" {
		cfg.HydraInternalURL = cfg.HydraPublicURL
	} else {
		cfg.HydraInternalURL = strings.TrimRight(strings.TrimSpace(cfg.HydraInternalURL), "/")
	}

	cfg.LogLevel = strings.ToLower(strings.TrimSpace(cfg.LogLevel))
	if cfg.LogLevel == "" {
		cfg.LogLevel = "info"
	}
	if _, err := zapcore.ParseLevel(cfg.LogLevel); err != nil {
		return Config{}, fmt.Errorf("invalid LOG_LEVEL: %v", err)
	}

	if cfg.RequestTimeout <= 0 {
		return Config{}, fmt.Errorf("invalid REQUEST_TIMEOUT: must be a positive duration")
	}
	if cfg.RedisTimeout <= 0 {
		return Config{}, fmt.Errorf("invalid REDIS_TIMEOUT: must be a positive duration")
	}
	if cfg.DBTimeout <= 0 {
		return Config{}, fmt.Errorf("invalid DB_TIMEOUT: must be a positive duration")
	}
	if cfg.ShutdownTimeout <= 0 {
		return Config{}, fmt.Errorf("invalid SHUTDOWN_TIMEOUT: must be a positive duration")
	}
	if cfg.UserRateLimit <= 0 {
		return Config{}, fmt.Errorf("invalid RATE_LIMIT_USER_PER_MIN: must be a positive integer")
	}
	if cfg.ProjectRateLimit <= 0 {
		return Config{}, fmt.Errorf("invalid RATE_LIMIT_PROJECT_PER_MIN: must be a positive integer")
	}

	cfg.PlanQuotas = make(map[string]int32)
	if cfg.PlanQuotaFree < 0 {
		return Config{}, fmt.Errorf("invalid PLAN_QUOTA_FREE: must be positive")
	}
	if cfg.PlanQuotaFree > 0 {
		cfg.PlanQuotas["free"] = int32(cfg.PlanQuotaFree)
	}
	if cfg.PlanQuotaPro < 0 {
		return Config{}, fmt.Errorf("invalid PLAN_QUOTA_PRO: must be positive")
	}
	if cfg.PlanQuotaPro > 0 {
		cfg.PlanQuotas["pro"] = int32(cfg.PlanQuotaPro)
	}

	if err := validateURL("DATABASE_URL", cfg.DatabaseURL); err != nil {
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
	if strings.TrimSpace(cfg.OAuthClientID) == "" || strings.TrimSpace(cfg.OAuthClientSecret) == "" {
		return Config{}, fmt.Errorf("invalid oauth client credentials: client id and secret must be non-empty")
	}

	return cfg, nil
}

func validateURL(key, raw string) error {
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("invalid %s: must be a valid absolute URL", key)
	}
	return nil
}
