package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/shipperizer/velvet-pulse/internal/domain"
)

type fakeStringKV struct {
	redis.Cmdable
	data   map[string]string
	failOp bool
}

func (f *fakeStringKV) Get(ctx context.Context, key string) *redis.StringCmd {
	cmd := redis.NewStringCmd(ctx)
	if f.failOp {
		cmd.SetErr(errors.New("redis down"))
		return cmd
	}
	v, ok := f.data[key]
	if !ok {
		cmd.SetErr(redis.Nil)
		return cmd
	}
	cmd.SetVal(v)
	return cmd
}

func (f *fakeStringKV) Set(ctx context.Context, key string, value any, _ time.Duration) *redis.StatusCmd {
	cmd := redis.NewStatusCmd(ctx)
	if f.failOp {
		cmd.SetErr(errors.New("redis down"))
		return cmd
	}
	f.data[key] = value.(string)
	cmd.SetVal("OK")
	return cmd
}

func TestRedisUserCache(t *testing.T) {
	uid := uuid.New()

	t.Run("cache miss populates redis and second call hits cache", func(t *testing.T) {
		kv := &fakeStringKV{data: make(map[string]string)}
		repo := &fakeUserRepo{user: domain.User{ID: uid}}
		cache := NewRedisUserCache(kv, repo, time.Second, zap.NewNop())

		u1, err := cache.UpsertUserBySub(context.Background(), "alice@example.com")
		if err != nil || u1.ID != uid {
			t.Fatalf("first call = (%v, %v), want %v", u1, err, uid)
		}
		if repo.calls != 1 {
			t.Fatalf("repo.calls = %d, want 1", repo.calls)
		}

		u2, err := cache.UpsertUserBySub(context.Background(), "alice@example.com")
		if err != nil || u2.ID != uid {
			t.Fatalf("second call = (%v, %v), want %v", u2, err, uid)
		}
		if repo.calls != 1 {
			t.Fatalf("repo.calls = %d, want 1 (cache hit)", repo.calls)
		}
	})

	t.Run("redis failure falls back to repo", func(t *testing.T) {
		kv := &fakeStringKV{data: make(map[string]string), failOp: true}
		repo := &fakeUserRepo{user: domain.User{ID: uid}}
		cache := NewRedisUserCache(kv, repo, time.Second, zap.NewNop())

		u, err := cache.UpsertUserBySub(context.Background(), "alice@example.com")
		if err != nil || u.ID != uid {
			t.Fatalf("fallback call = (%v, %v), want %v", u, err, uid)
		}
	})
}
