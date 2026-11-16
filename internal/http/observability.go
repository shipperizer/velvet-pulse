package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
)

// ReadinessChecker verifies that a downstream dependency is reachable.
type ReadinessChecker interface {
	Check(ctx context.Context) error
}

// ReadinessFunc adapts a function into a ReadinessChecker.
type ReadinessFunc func(ctx context.Context) error

// Check invokes the underlying readiness check function.
func (f ReadinessFunc) Check(ctx context.Context) error {
	return f(ctx)
}

type statusResponse struct {
	Status string `json:"status"`
}

type versionResponse struct {
	Version string `json:"version"`
}

// VersionHandler returns an HTTP handler that responds with the running service version.
func VersionHandler(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, versionResponse{Version: version})
	}
}

// StatusHandler returns an HTTP handler that checks dependency readiness within timeout.
func StatusHandler(checker ReadinessChecker, timeout time.Duration, log *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		if err := checker.Check(ctx); err != nil {
			if log != nil {
				log.Error("readiness check failed", zap.Error(err))
			}
			writeJSON(w, http.StatusServiceUnavailable, statusResponse{Status: "degraded"})
			return
		}

		writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
	}
}

// MetricsBundle holds an isolated Prometheus /metrics handler and HTTP duration middleware.
type MetricsBundle struct {
	Handler    http.Handler
	Middleware func(http.Handler) http.Handler
}

// NewMetricsBundle creates an isolated Prometheus registry with Go, process, and HTTP duration collectors.
func NewMetricsBundle() (MetricsBundle, error) {
	reg := prometheus.NewRegistry()
	if err := reg.Register(collectors.NewGoCollector()); err != nil {
		return MetricsBundle{}, fmt.Errorf("failed to register go collector: %v", err)
	}
	if err := reg.Register(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{})); err != nil {
		return MetricsBundle{}, fmt.Errorf("failed to register process collector: %v", err)
	}

	reqDuration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "Duration of HTTP requests in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "route", "status"})
	if err := reg.Register(reqDuration); err != nil {
		return MetricsBundle{}, fmt.Errorf("failed to register http duration histogram: %v", err)
	}

	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)

			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			route := "unmatched"
			if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.RoutePattern() != "" {
				route = rctx.RoutePattern()
			}
			reqDuration.WithLabelValues(r.Method, route, strconv.Itoa(status)).Observe(time.Since(start).Seconds())
		})
	}

	return MetricsBundle{
		Handler:    promhttp.HandlerFor(reg, promhttp.HandlerOpts{}),
		Middleware: mw,
	}, nil
}

// NewMetricsHandler creates an HTTP handler backed by an isolated Prometheus registry.
func NewMetricsHandler() (http.Handler, error) {
	b, err := NewMetricsBundle()
	if err != nil {
		return nil, err
	}
	return b.Handler, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
