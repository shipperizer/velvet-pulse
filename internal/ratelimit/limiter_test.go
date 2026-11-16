package ratelimit

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/shipperizer/e2b/internal/auth"
	"github.com/shipperizer/e2b/internal/domain"
)

type fakeRedis struct {
	redis.Cmdable
	counts map[string]int64
}

type fakePipe struct {
	redis.Pipeliner
	store *fakeRedis
	cmds  []func()
}

func (f *fakeRedis) Pipeline() redis.Pipeliner {
	return &fakePipe{store: f}
}

func (p *fakePipe) Incr(ctx context.Context, key string) *redis.IntCmd {
	cmd := redis.NewIntCmd(ctx)
	p.cmds = append(p.cmds, func() {
		p.store.counts[key]++
		cmd.SetVal(p.store.counts[key])
	})
	return cmd
}

func (p *fakePipe) Expire(ctx context.Context, _ string, _ time.Duration) *redis.BoolCmd {
	cmd := redis.NewBoolCmd(ctx)
	p.cmds = append(p.cmds, func() { cmd.SetVal(true) })
	return cmd
}

func (p *fakePipe) Get(ctx context.Context, key string) *redis.StringCmd {
	cmd := redis.NewStringCmd(ctx)
	p.cmds = append(p.cmds, func() {
		v, ok := p.store.counts[key]
		if !ok {
			cmd.SetErr(redis.Nil)
			return
		}
		cmd.SetVal(strconv.FormatInt(v, 10))
	})
	return cmd
}

func (p *fakePipe) Exec(_ context.Context) ([]redis.Cmder, error) {
	for _, fn := range p.cmds {
		fn()
	}
	return nil, nil
}

func TestSlidingWindowLimiter(t *testing.T) {
	// Fixed timestamp at 15 seconds into minute 100 (weight = 45/60 = 0.75).
	now := time.Unix(100*60+15, 0).UTC()
	rdb := &fakeRedis{
		counts: map[string]int64{
			"rl:user:u1:99": 4, // floor(4 * 0.75) = 3
		},
	}

	limiter := NewSlidingWindowLimiter(rdb, time.Second)
	limiter.now = func() time.Time { return now }

	// Limit = 5: prev weighted = 3.
	// Req 1: 3 + 1 = 4 (allowed, remaining 1)
	// Req 2: 3 + 2 = 5 (allowed, remaining 0)
	// Req 3: 3 + 3 = 6 (blocked, remaining 0)
	tests := []struct {
		name      string
		wantAllow bool
		wantRem   int64
	}{
		{name: "first request allowed", wantAllow: true, wantRem: 1},
		{name: "second request at limit", wantAllow: true, wantRem: 0},
		{name: "third request exceeds limit", wantAllow: false, wantRem: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := limiter.Allow(context.Background(), "user:u1", 5)
			if err != nil {
				t.Fatalf("Allow failed: %v", err)
			}
			if res.Allowed != tc.wantAllow {
				t.Errorf("Allowed = %v, want %v", res.Allowed, tc.wantAllow)
			}
			if res.Remaining != tc.wantRem {
				t.Errorf("Remaining = %d, want %d", res.Remaining, tc.wantRem)
			}
		})
	}
}

func TestRateLimitMiddlewares(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	rdb := &fakeRedis{counts: make(map[string]int64)}
	limiter := NewSlidingWindowLimiter(rdb, time.Second)
	limiter.now = func() time.Time { return time.Unix(100*60, 0).UTC() }

	userID := uuid.New()
	projID := uuid.New()

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(auth.ContextWithUserID(req.Context(), userID)))
		})
	})
	r.Use(UserEndpointMiddleware(limiter, 2, discardLog))
	r.With(ProjectMiddleware(limiter, 3, discardLog)).Get("/v1/projects/{id}/sandboxes", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/v1/projects/"+projID.String()+"/sandboxes", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("req %d status = %d, want 200", i, rec.Code)
		}
	}

	// 3rd request hits per-user/endpoint limit of 2 -> 429
	req := httptest.NewRequest(http.MethodGet, "/v1/projects/"+projID.String()+"/sandboxes", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("3rd req status = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Errorf("expected Retry-After header on 429")
	}
}

type fakePlanCache struct {
	plan domain.Plan
	err  error
}

func (f *fakePlanCache) GetProjectPlan(_ context.Context, _ uuid.UUID) (domain.Plan, error) {
	if f.err != nil {
		return domain.Plan{}, f.err
	}
	return f.plan, nil
}

func (f *fakePlanCache) SetProjectPlan(_ context.Context, _ uuid.UUID, plan domain.Plan) error {
	f.plan = plan
	return f.err
}

func TestProjectPlanMiddleware(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	userID := uuid.New()
	projID := uuid.New()

	tests := []struct {
		name         string
		plan         domain.Plan
		cacheErr     error
		fallbackUser int64
		fallbackProj int64
		requests     int
		wantOK       int
		want429      int
	}{
		{
			name: "pro plan raises both user and project limits",
			plan: domain.Plan{
				Name:                   "pro",
				MaxRunningSandboxes:    50,
				UserRateLimitPerMin:    5,
				ProjectRateLimitPerMin: 5,
			},
			fallbackUser: 2,
			fallbackProj: 3,
			requests:     6,
			wantOK:       5,
			want429:      1,
		},
		{
			name: "free plan enforces user limit below project limit",
			plan: domain.Plan{
				Name:                   "free",
				MaxRunningSandboxes:    5,
				UserRateLimitPerMin:    2,
				ProjectRateLimitPerMin: 10,
			},
			fallbackUser: 60,
			fallbackProj: 300,
			requests:     4,
			wantOK:       2,
			want429:      2,
		},
		{
			name:         "cache error falls back to configured limits",
			cacheErr:     errors.New("redis down"),
			fallbackUser: 2,
			fallbackProj: 10,
			requests:     3,
			wantOK:       2,
			want429:      1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rdb := &fakeRedis{counts: make(map[string]int64)}
			limiter := NewSlidingWindowLimiter(rdb, time.Second)
			limiter.now = func() time.Time { return time.Unix(100*60, 0).UTC() }

			cache := &fakePlanCache{plan: tc.plan, err: tc.cacheErr}

			r := chi.NewRouter()
			r.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					next.ServeHTTP(w, req.WithContext(auth.ContextWithUserID(req.Context(), userID)))
				})
			})
			r.With(ProjectPlanMiddleware(limiter, cache, tc.fallbackUser, tc.fallbackProj, discardLog)).
				Get("/v1/projects/{id}/sandboxes", func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusOK)
				})

			var gotOK, got429 int
			for i := 0; i < tc.requests; i++ {
				req := httptest.NewRequest(http.MethodGet, "/v1/projects/"+projID.String()+"/sandboxes", nil)
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				switch rec.Code {
				case http.StatusOK:
					gotOK++
				case http.StatusTooManyRequests:
					got429++
				default:
					t.Fatalf("unexpected status %d", rec.Code)
				}
			}
			if gotOK != tc.wantOK || got429 != tc.want429 {
				t.Fatalf("got ok=%d 429=%d, want ok=%d 429=%d", gotOK, got429, tc.wantOK, tc.want429)
			}
		})
	}
}
