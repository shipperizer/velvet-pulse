package http

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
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
func StatusHandler(checker ReadinessChecker, timeout time.Duration, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		if err := checker.Check(ctx); err != nil {
			if log != nil {
				log.Error("readiness check failed", "error", err)
			}
			writeJSON(w, http.StatusServiceUnavailable, statusResponse{Status: "degraded"})
			return
		}

		writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
	}
}

// NewMetricsHandler creates an HTTP handler backed by an isolated Prometheus registry
// with default Go runtime and process collectors.
func NewMetricsHandler() (http.Handler, error) {
	reg := prometheus.NewRegistry()
	if err := reg.Register(collectors.NewGoCollector()); err != nil {
		return nil, fmt.Errorf("failed to register go collector: %v", err)
	}
	if err := reg.Register(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{})); err != nil {
		return nil, fmt.Errorf("failed to register process collector: %v", err)
	}
	return promhttp.HandlerFor(reg, promhttp.HandlerOpts{}), nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
