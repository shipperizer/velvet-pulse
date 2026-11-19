package ratelimit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/shipperizer/velvet-pulse/internal/auth"
	"github.com/shipperizer/velvet-pulse/internal/domain"
)

const windowSeconds = 60

// Result describes the outcome of a rate-limit evaluation.
type Result struct {
	Allowed    bool
	Limit      int64
	Remaining  int64
	RetryAfter int64
}

// Limiter evaluates whether a request in scope is within its rate limit.
type Limiter interface {
	Allow(ctx context.Context, scope string, limit int64) (Result, error)
}

// SlidingWindowLimiter implements a Lua-free 2-bucket sliding-window rate limiter in Redis.
type SlidingWindowLimiter struct {
	client  redis.Cmdable
	timeout time.Duration
	now     func() time.Time
}

// NewSlidingWindowLimiter creates a SlidingWindowLimiter using Redis and a per-call timeout.
func NewSlidingWindowLimiter(client redis.Cmdable, timeout time.Duration) *SlidingWindowLimiter {
	return &SlidingWindowLimiter{
		client:  client,
		timeout: timeout,
		now:     time.Now,
	}
}

// Allow increments the current 1-minute bucket and blends the previous bucket by elapsed seconds.
func (l *SlidingWindowLimiter) Allow(ctx context.Context, scope string, limit int64) (Result, error) {
	now := l.now().UTC()
	currBucket := now.Unix() / windowSeconds
	prevBucket := currBucket - 1

	currKey := fmt.Sprintf("rl:%s:%d", scope, currBucket)
	prevKey := fmt.Sprintf("rl:%s:%d", scope, prevBucket)

	opCtx, cancel := context.WithTimeout(ctx, l.timeout)
	defer cancel()

	pipe := l.client.Pipeline()
	incrCmd := pipe.Incr(opCtx, currKey)
	pipe.Expire(opCtx, currKey, 2*windowSeconds*time.Second)
	prevCmd := pipe.Get(opCtx, prevKey)
	_, err := pipe.Exec(opCtx)
	if err != nil && !errors.Is(err, redis.Nil) {
		return Result{}, fmt.Errorf("failed to evaluate rate limit: %v", err)
	}

	var prevCount int64
	if prevErr := prevCmd.Err(); prevErr == nil {
		prevCount, _ = prevCmd.Int64()
	} else if !errors.Is(prevErr, redis.Nil) {
		return Result{}, fmt.Errorf("failed to read previous rate limit bucket: %v", prevErr)
	}

	elapsed := now.Unix() % windowSeconds
	weight := float64(windowSeconds-elapsed) / float64(windowSeconds)
	estimate := int64(math.Floor(float64(prevCount)*weight)) + incrCmd.Val()

	allowed := estimate <= limit
	remaining := max(limit-estimate, 0)
	retryAfter := max(windowSeconds-elapsed, 1)

	return Result{
		Allowed:    allowed,
		Limit:      limit,
		Remaining:  remaining,
		RetryAfter: retryAfter,
	}, nil
}

// UserEndpointMiddleware enforces a per-user, per-route sliding-window rate limit.
func UserEndpointMiddleware(limiter Limiter, limit int64, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := auth.UserIDFromContext(r.Context())
			if !ok {
				next.ServeHTTP(w, r)
				return
			}

			pattern := r.URL.Path
			if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.RoutePattern() != "" {
				pattern = rctx.RoutePattern()
			}
			scope := fmt.Sprintf("user:%s:%s:%s", userID.String(), r.Method, pattern)
			enforce(w, r, next, limiter, scope, limit, log)
		})
	}
}

// ProjectMiddleware enforces a per-project sliding-window rate limit across all project members.
func ProjectMiddleware(limiter Limiter, limit int64, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			projectID := chi.URLParam(r, "id")
			if projectID == "" {
				next.ServeHTTP(w, r)
				return
			}

			scope := fmt.Sprintf("proj:%s", projectID)
			enforce(w, r, next, limiter, scope, limit, log)
		})
	}
}

// ProjectPlanMiddleware enforces plan-specific per-user and per-project sliding-window rate limits on project routes.
func ProjectPlanMiddleware(limiter Limiter, plans domain.PlanCache, fallbackUserLimit, fallbackProjectLimit int64, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			projectID := chi.URLParam(r, "id")
			if projectID == "" {
				next.ServeHTTP(w, r)
				return
			}

			userLimit := fallbackUserLimit
			projectLimit := fallbackProjectLimit

			if plans != nil {
				if pid, parseErr := uuid.Parse(projectID); parseErr == nil {
					plan, err := plans.GetProjectPlan(r.Context(), pid)
					if err == nil {
						if plan.UserRateLimitPerMin > 0 {
							userLimit = plan.UserRateLimitPerMin
						}
						if plan.ProjectRateLimitPerMin > 0 {
							projectLimit = plan.ProjectRateLimitPerMin
						}
					} else if !errors.Is(err, domain.ErrNotFound) && log != nil {
						log.Warn("failed to resolve project plan for rate limit, using defaults", zap.String("project_id", projectID), zap.Error(err))
					}
				}
			}

			if userID, ok := auth.UserIDFromContext(r.Context()); ok {
				pattern := r.URL.Path
				if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.RoutePattern() != "" {
					pattern = rctx.RoutePattern()
				}
				userScope := fmt.Sprintf("user:%s:proj:%s:%s:%s", userID.String(), projectID, r.Method, pattern)
				if !checkLimit(w, r, limiter, userScope, userLimit, log) {
					return
				}
			}

			projScope := fmt.Sprintf("proj:%s", projectID)
			enforce(w, r, next, limiter, projScope, projectLimit, log)
		})
	}
}

func checkLimit(w http.ResponseWriter, r *http.Request, limiter Limiter, scope string, limit int64, log *zap.Logger) bool {
	res, err := limiter.Allow(r.Context(), scope, limit)
	if err != nil {
		if log != nil {
			log.Warn("rate limiter error, allowing request", zap.String("scope", scope), zap.Error(err))
		}
		return true
	}

	w.Header().Set("X-RateLimit-Limit", strconv.FormatInt(res.Limit, 10))
	w.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(res.Remaining, 10))

	if !res.Allowed {
		w.Header().Set("Retry-After", strconv.FormatInt(res.RetryAfter, 10))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "rate limit exceeded"})
		return false
	}
	return true
}

func enforce(w http.ResponseWriter, r *http.Request, next http.Handler, limiter Limiter, scope string, limit int64, log *zap.Logger) {
	res, err := limiter.Allow(r.Context(), scope, limit)
	if err != nil {
		if log != nil {
			log.Warn("rate limiter error, allowing request", zap.String("scope", scope), zap.Error(err))
		}
		next.ServeHTTP(w, r)
		return
	}

	w.Header().Set("X-RateLimit-Limit", strconv.FormatInt(res.Limit, 10))
	w.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(res.Remaining, 10))

	if !res.Allowed {
		w.Header().Set("Retry-After", strconv.FormatInt(res.RetryAfter, 10))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "rate limit exceeded"})
		return
	}

	next.ServeHTTP(w, r)
}
