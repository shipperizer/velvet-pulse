package http

import (
	"encoding/json"
	"go.uber.org/zap"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/shipperizer/velvet-pulse/internal/version"
)

// AuthRoutes defines HTTP handlers and middleware for authentication routes.
type AuthRoutes struct {
	Login      http.HandlerFunc
	Callback   http.HandlerFunc
	Me         http.HandlerFunc
	Middleware func(http.Handler) http.Handler
}

// V1Routes defines handlers and middleware for /v1 project and sandbox routes.
type V1Routes struct {
	BearerAuth       func(http.Handler) http.Handler
	ProvisionUser    func(http.Handler) http.Handler
	UserRateLimit    func(http.Handler) http.Handler
	ProjectRateLimit func(http.Handler) http.Handler
	RequireMember    func(http.Handler) http.Handler
	Projects         *ProjectHandler
	Sandboxes        *SandboxHandler
	Plans            *PlanHandler
}

// RouterDeps holds dependencies required to build the HTTP router.
type RouterDeps struct {
	Logger            *zap.Logger
	Readiness         ReadinessChecker
	RedisTimeout      time.Duration
	MetricsHandler    http.Handler
	MetricsMiddleware func(http.Handler) http.Handler
	Auth              *AuthRoutes
	V1                *V1Routes
}

const maxRequestBodyBytes = 1 << 20 // 1 MB

// NewRouter constructs the chi/v5 HTTP router with observability, auth, and /v1 routes.
func NewRouter(deps RouterDeps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(maxBodySizeMiddleware(maxRequestBodyBytes))
	if deps.MetricsMiddleware != nil {
		r.Use(deps.MetricsMiddleware)
	}

	r.Get("/version", VersionHandler(version.Version))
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

	if deps.V1 != nil {
		r.Route("/v1", func(v1 chi.Router) {
			if deps.V1.BearerAuth != nil {
				v1.Use(deps.V1.BearerAuth)
			}
			if deps.V1.ProvisionUser != nil {
				v1.Use(deps.V1.ProvisionUser)
			}

			v1.Group(func(top chi.Router) {
				if deps.V1.UserRateLimit != nil {
					top.Use(deps.V1.UserRateLimit)
				}
				if deps.V1.Plans != nil {
					top.Get("/plans", deps.V1.Plans.List)
				}
				if deps.V1.Projects != nil {
					top.Post("/projects", deps.V1.Projects.Create)
					top.Get("/projects", deps.V1.Projects.List)
				}
				if deps.V1.Sandboxes != nil {
					top.Delete("/sandboxes/{id}", deps.V1.Sandboxes.Stop)
				}
			})

			v1.Route("/projects/{id}", func(proj chi.Router) {
				if deps.V1.RequireMember != nil {
					proj.Use(deps.V1.RequireMember)
				}
				if deps.V1.ProjectRateLimit != nil {
					proj.Use(deps.V1.ProjectRateLimit)
				}
				if deps.V1.Projects != nil {
					proj.Post("/members", deps.V1.Projects.AddMember)
					proj.Patch("/plan", deps.V1.Projects.UpdatePlan)
				}
				if deps.V1.Sandboxes != nil {
					proj.Post("/sandboxes", deps.V1.Sandboxes.Create)
					proj.Get("/sandboxes", deps.V1.Sandboxes.List)
				}
			})
		})
	}

	return r
}

func maxBodySizeMiddleware(limit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			next.ServeHTTP(w, r)
		})
	}
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
