package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shipperizer/e2b/internal/version"
)

func TestStatusHandler(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))

	tests := []struct {
		name       string
		checker    ReadinessChecker
		timeout    time.Duration
		wantCode   int
		wantStatus string
	}{
		{
			name: "healthy dependency",
			checker: ReadinessFunc(func(_ context.Context) error {
				return nil
			}),
			timeout:    time.Second,
			wantCode:   http.StatusOK,
			wantStatus: "ok",
		},
		{
			name: "failing dependency",
			checker: ReadinessFunc(func(_ context.Context) error {
				return errors.New("connection refused")
			}),
			timeout:    time.Second,
			wantCode:   http.StatusServiceUnavailable,
			wantStatus: "degraded",
		},
		{
			name: "timed out dependency",
			checker: ReadinessFunc(func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			}),
			timeout:    10 * time.Millisecond,
			wantCode:   http.StatusServiceUnavailable,
			wantStatus: "degraded",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			metrics, err := NewMetricsHandler()
			if err != nil {
				t.Fatalf("NewMetricsHandler failed: %v", err)
			}
			router := NewRouter(RouterDeps{
				Logger:         discardLog,
				Readiness:      tc.checker,
				RedisTimeout:   tc.timeout,
				MetricsHandler: metrics,
			})

			req := httptest.NewRequest(http.MethodGet, "/status", nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("status code = %d, want %d", rec.Code, tc.wantCode)
			}

			var body statusResponse
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("failed to decode body: %v", err)
			}
			if body.Status != tc.wantStatus {
				t.Errorf("body.Status = %q, want %q", body.Status, tc.wantStatus)
			}
		})
	}
}

func TestMetricsEndpoint(t *testing.T) {
	metrics, err := NewMetricsHandler()
	if err != nil {
		t.Fatalf("NewMetricsHandler failed: %v", err)
	}
	router := NewRouter(RouterDeps{
		MetricsHandler: metrics,
	})

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d", rec.Code, http.StatusOK)
	}

	payload := rec.Body.String()
	for _, wantMetric := range []string{"go_goroutines", "go_memstats_", "process_cpu_seconds_total"} {
		if !strings.Contains(payload, wantMetric) {
			t.Errorf("expected metric %q in /metrics output", wantMetric)
		}
	}
}

func TestVersionEndpoint(t *testing.T) {
	router := NewRouter(RouterDeps{})

	req := httptest.NewRequest(http.MethodGet, "/version", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var body versionResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode body: %v", err)
	}
	if body.Version != version.Version {
		t.Errorf("body.Version = %q, want %q", body.Version, version.Version)
	}
}
