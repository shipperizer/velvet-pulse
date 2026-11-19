package config

import (
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr bool
		check   func(t *testing.T, cfg Config)
	}{
		{
			name: "defaults",
			env:  map[string]string{},
			check: func(t *testing.T, cfg Config) {
				if cfg.ListenAddr != ":8080" {
					t.Errorf("ListenAddr = %q, want :8080", cfg.ListenAddr)
				}
				if cfg.HydraPublicURL != "http://localhost:4444" {
					t.Errorf("HydraPublicURL = %q, want http://localhost:4444", cfg.HydraPublicURL)
				}
				if cfg.HydraInternalURL != "http://localhost:4444" {
					t.Errorf("HydraInternalURL = %q, want http://localhost:4444", cfg.HydraInternalURL)
				}
				if cfg.RequestTimeout != 5*time.Second {
					t.Errorf("RequestTimeout = %v, want 5s", cfg.RequestTimeout)
				}
				if cfg.CookieSecure {
					t.Errorf("CookieSecure = true, want false")
				}
				if cfg.DatabaseURL != "postgres://sandbox:sandbox@localhost:5432/sandbox?sslmode=disable" {
					t.Errorf("DatabaseURL = %q, want default postgres URL", cfg.DatabaseURL)
				}
				if cfg.LogLevel != "info" {
					t.Errorf("LogLevel = %q, want info", cfg.LogLevel)
				}
				if cfg.UserRateLimit != 60 || cfg.ProjectRateLimit != 300 {
					t.Errorf("rate limits = (%d, %d), want (60, 300)", cfg.UserRateLimit, cfg.ProjectRateLimit)
				}
				if len(cfg.PlanQuotas) != 0 {
					t.Errorf("PlanQuotas = %v, want empty map when env vars unset", cfg.PlanQuotas)
				}
			},
		},
		{
			name: "custom hydra internal url and timeouts",
			env: map[string]string{
				"API_ADDR":                   ":9090",
				"DATABASE_URL":               "postgres://user:pass@postgres:5432/sandbox",
				"HYDRA_PUBLIC_URL":           "http://localhost:4444/",
				"HYDRA_INTERNAL_URL":         "http://hydra:4444/",
				"COOKIE_SECURE":              "true",
				"LOG_LEVEL":                  "debug",
				"REQUEST_TIMEOUT":            "3s",
				"REDIS_TIMEOUT":              "1s",
				"DB_TIMEOUT":                 "4s",
				"RATE_LIMIT_USER_PER_MIN":    "120",
				"RATE_LIMIT_PROJECT_PER_MIN": "600",
				"PLAN_QUOTA_FREE":            "10",
				"PLAN_QUOTA_PRO":             "100",
			},
			check: func(t *testing.T, cfg Config) {
				if cfg.ListenAddr != ":9090" {
					t.Errorf("ListenAddr = %q, want :9090", cfg.ListenAddr)
				}
				if cfg.DatabaseURL != "postgres://user:pass@postgres:5432/sandbox" {
					t.Errorf("DatabaseURL = %q", cfg.DatabaseURL)
				}
				if cfg.HydraPublicURL != "http://localhost:4444" {
					t.Errorf("HydraPublicURL = %q, want trimmed URL", cfg.HydraPublicURL)
				}
				if cfg.HydraInternalURL != "http://hydra:4444" {
					t.Errorf("HydraInternalURL = %q, want http://hydra:4444", cfg.HydraInternalURL)
				}
				if !cfg.CookieSecure {
					t.Errorf("CookieSecure = false, want true")
				}
				if cfg.LogLevel != "debug" {
					t.Errorf("LogLevel = %q, want debug", cfg.LogLevel)
				}
				if cfg.RequestTimeout != 3*time.Second {
					t.Errorf("RequestTimeout = %v, want 3s", cfg.RequestTimeout)
				}
				if cfg.RedisTimeout != 1*time.Second {
					t.Errorf("RedisTimeout = %v, want 1s", cfg.RedisTimeout)
				}
				if cfg.DBTimeout != 4*time.Second {
					t.Errorf("DBTimeout = %v, want 4s", cfg.DBTimeout)
				}
				if cfg.UserRateLimit != 120 || cfg.ProjectRateLimit != 600 {
					t.Errorf("rate limits = (%d, %d), want (120, 600)", cfg.UserRateLimit, cfg.ProjectRateLimit)
				}
				if cfg.PlanQuotas["free"] != 10 || cfg.PlanQuotas["pro"] != 100 {
					t.Errorf("PlanQuotas = %v, want free=10, pro=100", cfg.PlanQuotas)
				}
			},
		},
		{
			name: "empty plan quota overrides ignored",
			env: map[string]string{
				"PLAN_QUOTA_FREE": "",
				"PLAN_QUOTA_PRO":  "",
			},
			check: func(t *testing.T, cfg Config) {
				if len(cfg.PlanQuotas) != 0 {
					t.Errorf("PlanQuotas = %v, want empty map", cfg.PlanQuotas)
				}
			},
		},
		{
			name: "invalid log level",
			env: map[string]string{
				"LOG_LEVEL": "verbose",
			},
			wantErr: true,
		},
		{
			name: "invalid rate limit",
			env: map[string]string{
				"RATE_LIMIT_USER_PER_MIN": "0",
			},
			wantErr: true,
		},
		{
			name: "invalid hydra url",
			env: map[string]string{
				"HYDRA_PUBLIC_URL": "not-a-url",
			},
			wantErr: true,
		},
		{
			name: "invalid cookie secure bool",
			env: map[string]string{
				"COOKIE_SECURE": "maybe",
			},
			wantErr: true,
		},
		{
			name: "non-positive timeout",
			env: map[string]string{
				"REDIS_TIMEOUT": "0s",
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := LoadFromEnv()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.check != nil {
				tc.check(t, cfg)
			}
		})
	}
}
