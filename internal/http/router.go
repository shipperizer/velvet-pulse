package http

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// AuthRoutes defines HTTP handlers and middleware for authentication routes.
type AuthRoutes struct {
	Login      http.HandlerFunc
	Callback   http.HandlerFunc
	Me         http.HandlerFunc
	Middleware func(http.Handler) http.Handler
}

// RouterDeps holds dependencies required to build the HTTP router.
type RouterDeps struct {
	Logger         *slog.Logger
	Readiness      ReadinessChecker
	RedisTimeout   time.Duration
	MetricsHandler http.Handler
	Auth           *AuthRoutes
}

// NewRouter constructs the chi/v5 HTTP router with observability and auth routes.
func NewRouter(deps RouterDeps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)

	if deps.Readiness != nil {
		r.Get("/status", StatusHandler(deps.Readiness, deps.RedisTimeout, deps.Logger))
	}
	if deps.MetricsHandler != nil {
		r.Handle("/metrics", deps.MetricsHandler)
	}

	if deps.Auth != nil {
		r.Get("/auth/login", deps.Auth.Login)
		r.Get("/auth/callback", deps.Auth.Callback)
		if deps.Auth.Middleware != nil && deps.Auth.Me != nil {
			r.Group(func(pr chi.Router) {
				pr.Use(deps.Auth.Middleware)
				pr.Get("/auth/me", deps.Auth.Me)
			})
		}
	}

	return r
}
