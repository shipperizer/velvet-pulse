package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/shipperizer/e2b/internal/domain"
)

type fakePlanRepo struct {
	plan  domain.Plan
	err   error
	calls int
}

func (f *fakePlanRepo) UpsertPlan(_ context.Context, plan domain.Plan) (domain.Plan, error) {
	return plan, f.err
}

func (f *fakePlanRepo) ListPlans(_ context.Context) ([]domain.Plan, error) {
	return []domain.Plan{f.plan}, f.err
}

func (f *fakePlanRepo) GetProjectPlan(_ context.Context, _ uuid.UUID) (domain.Plan, error) {
	f.calls++
	if f.err != nil {
		return domain.Plan{}, f.err
	}
	return f.plan, nil
}

type fakePlanRedis struct {
	redis.Cmdable
	data map[string]string
	err  error
}

func (f *fakePlanRedis) Get(_ context.Context, key string) *redis.StringCmd {
	if f.err != nil {
		return redis.NewStringResult("", f.err)
	}
	val, ok := f.data[key]
	if !ok {
		return redis.NewStringResult("", redis.Nil)
	}
	return redis.NewStringResult(val, nil)
}

func (f *fakePlanRedis) Set(_ context.Context, key string, value interface{}, _ time.Duration) *redis.StatusCmd {
	if f.err != nil {
		return redis.NewStatusResult("", f.err)
	}
	if f.data == nil {
		f.data = make(map[string]string)
	}
	switch v := value.(type) {
	case []byte:
		f.data[key] = string(v)
	case string:
		f.data[key] = v
	}
	return redis.NewStatusResult("OK", nil)
}

func TestRedisPlanCache(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	pid := uuid.New()
	proPlan := domain.Plan{
		Name:                   "pro",
		MaxRunningSandboxes:    50,
		ProjectRateLimitPerMin: 10000,
		UserRateLimitPerMin:    10000,
	}

	t.Run("miss populates cache then hits redis", func(t *testing.T) {
		r := &fakePlanRedis{data: make(map[string]string)}
		repo := &fakePlanRepo{plan: proPlan}
		cache := NewRedisPlanCache(r, repo, time.Second, discardLog)

		got, err := cache.GetProjectPlan(context.Background(), pid)
		if err != nil {
			t.Fatalf("GetProjectPlan failed: %v", err)
		}
		if got.Name != "pro" || got.ProjectRateLimitPerMin != 10000 || got.UserRateLimitPerMin != 10000 {
			t.Fatalf("unexpected plan: %+v", got)
		}
		if repo.calls != 1 {
			t.Fatalf("expected 1 repo call, got %d", repo.calls)
		}

		// Second call should hit Redis without calling repo.
		got2, err := cache.GetProjectPlan(context.Background(), pid)
		if err != nil {
			t.Fatalf("second GetProjectPlan failed: %v", err)
		}
		if got2.Name != "pro" || repo.calls != 1 {
			t.Fatalf("expected cache hit with 1 total repo call, got plan=%+v calls=%d", got2, repo.calls)
		}
	})

	t.Run("redis error falls back to repo", func(t *testing.T) {
		r := &fakePlanRedis{err: errors.New("redis down")}
		repo := &fakePlanRepo{plan: proPlan}
		cache := NewRedisPlanCache(r, repo, time.Second, discardLog)

		got, err := cache.GetProjectPlan(context.Background(), pid)
		if err != nil {
			t.Fatalf("GetProjectPlan failed on redis fallback: %v", err)
		}
		if got.Name != "pro" || repo.calls != 1 {
			t.Fatalf("unexpected fallback result: plan=%+v calls=%d", got, repo.calls)
		}
	})

	t.Run("set updates cached plan", func(t *testing.T) {
		r := &fakePlanRedis{data: make(map[string]string)}
		repo := &fakePlanRepo{plan: domain.Plan{Name: "free", MaxRunningSandboxes: 5, ProjectRateLimitPerMin: 300, UserRateLimitPerMin: 60}}
		cache := NewRedisPlanCache(r, repo, time.Second, discardLog)

		if err := cache.SetProjectPlan(context.Background(), pid, proPlan); err != nil {
			t.Fatalf("SetProjectPlan failed: %v", err)
		}
		got, err := cache.GetProjectPlan(context.Background(), pid)
		if err != nil {
			t.Fatalf("GetProjectPlan failed: %v", err)
		}
		if got.Name != "pro" || repo.calls != 0 {
			t.Fatalf("expected pro from cache with 0 repo calls, got plan=%+v calls=%d", got, repo.calls)
		}
	})
}
