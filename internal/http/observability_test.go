package http

import (
	"context"
	"encoding/json"
	"errors"
	"go.uber.org/zap"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shipperizer/velvet-pulse/internal/version"
)

func TestStatusHandler(t *testing.T) {
	discardLog := zap.NewNop()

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
	bundle, err := NewMetricsBundle()
	if err != nil {
		t.Fatalf("NewMetricsBundle failed: %v", err)
	}
	router := NewRouter(RouterDeps{
		Readiness: ReadinessFunc(func(_ context.Context) error {
			return nil
		}),
		RedisTimeout:      time.Second,
		MetricsHandler:    bundle.Handler,
		MetricsMiddleware: bundle.Middleware,
	})

	// Hit /status first so the HTTP duration histogram records a sample.
	statusReq := httptest.NewRequest(http.MethodGet, "/status", nil)
	statusRec := httptest.NewRecorder()
	router.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("/status code = %d, want 200", statusRec.Code)
	}

	// Hit an unknown path so unmatched route labels stay bounded.
	notFoundReq := httptest.NewRequest(http.MethodGet, "/does-not-exist/12345", nil)
	notFoundRec := httptest.NewRecorder()
	router.ServeHTTP(notFoundRec, notFoundReq)
	if notFoundRec.Code != http.StatusNotFound {
		t.Fatalf("/does-not-exist code = %d, want 404", notFoundRec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d", rec.Code, http.StatusOK)
	}

	payload := rec.Body.String()
	for _, wantMetric := range []string{
		"go_goroutines",
		"go_memstats_",
		"process_cpu_seconds_total",
		`http_request_duration_seconds_count{method="GET",route="/status",status="200"} 1`,
		`http_request_duration_seconds_count{method="GET",route="unmatched",status="404"} 1`,
	} {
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
