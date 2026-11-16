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

type fakeProjectRepo struct {
	members []uuid.UUID
	calls   int
	err     error
}

func (f *fakeProjectRepo) CreateProject(_ context.Context, _ uuid.UUID, _, _ string) (domain.Project, error) {
	return domain.Project{}, nil
}

func (f *fakeProjectRepo) ListProjectsByUser(_ context.Context, _ uuid.UUID) ([]domain.Project, error) {
	return nil, nil
}

func (f *fakeProjectRepo) AddProjectMember(_ context.Context, _, _, _ uuid.UUID, _ string) error {
	return nil
}

func (f *fakeProjectRepo) ListProjectMemberIDs(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.members, nil
}

func (f *fakeProjectRepo) UpdateProjectPlan(_ context.Context, _, _ uuid.UUID, _ string) (domain.Project, domain.Plan, error) {
	return domain.Project{}, domain.Plan{}, f.err
}

type fakeRedisClient struct {
	redis.Cmdable
	sets   map[string]map[string]bool
	failOp bool
}

func newFakeRedisClient() *fakeRedisClient {
	return &fakeRedisClient{sets: make(map[string]map[string]bool)}
}

type fakePipeliner struct {
	redis.Pipeliner
	store  *fakeRedisClient
	cmds   []func()
	failOp bool
}

func (f *fakeRedisClient) Pipeline() redis.Pipeliner {
	return &fakePipeliner{store: f, failOp: f.failOp}
}

func (p *fakePipeliner) Exists(ctx context.Context, keys ...string) *redis.IntCmd {
	cmd := redis.NewIntCmd(ctx)
	p.cmds = append(p.cmds, func() {
		if _, ok := p.store.sets[keys[0]]; ok {
			cmd.SetVal(1)
		} else {
			cmd.SetVal(0)
		}
	})
	return cmd
}

func (p *fakePipeliner) SIsMember(ctx context.Context, key string, member any) *redis.BoolCmd {
	cmd := redis.NewBoolCmd(ctx)
	p.cmds = append(p.cmds, func() {
		s := p.store.sets[key]
		cmd.SetVal(s != nil && s[member.(string)])
	})
	return cmd
}

func (p *fakePipeliner) SAdd(ctx context.Context, key string, members ...any) *redis.IntCmd {
	cmd := redis.NewIntCmd(ctx)
	p.cmds = append(p.cmds, func() {
		if p.store.sets[key] == nil {
			p.store.sets[key] = make(map[string]bool)
		}
		for _, m := range members {
			p.store.sets[key][m.(string)] = true
		}
		cmd.SetVal(int64(len(members)))
	})
	return cmd
}

func (p *fakePipeliner) Expire(ctx context.Context, _ string, _ time.Duration) *redis.BoolCmd {
	cmd := redis.NewBoolCmd(ctx)
	p.cmds = append(p.cmds, func() { cmd.SetVal(true) })
	return cmd
}

func (p *fakePipeliner) Exec(_ context.Context) ([]redis.Cmder, error) {
	if p.failOp {
		return nil, errors.New("redis unavailable")
	}
	for _, fn := range p.cmds {
		fn()
	}
	return nil, nil
}

func TestRedisMembershipCache(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	projID := uuid.New()
	memberID := uuid.New()
	otherID := uuid.New()

	t.Run("cache miss populates redis and second check hits cache", func(t *testing.T) {
		rdb := newFakeRedisClient()
		repo := &fakeProjectRepo{members: []uuid.UUID{memberID}}
		cache := NewRedisMembershipCache(rdb, repo, time.Second, discardLog)

		ok, err := cache.IsMember(context.Background(), projID, memberID)
		if err != nil || !ok {
			t.Fatalf("first IsMember = (%v, %v), want (true, nil)", ok, err)
		}
		if repo.calls != 1 {
			t.Fatalf("repo.calls = %d, want 1", repo.calls)
		}

		// Second call should hit Redis without querying repo.
		ok, err = cache.IsMember(context.Background(), projID, memberID)
		if err != nil || !ok {
			t.Fatalf("second IsMember = (%v, %v), want (true, nil)", ok, err)
		}
		if repo.calls != 1 {
			t.Fatalf("repo.calls = %d, want 1 (cache hit)", repo.calls)
		}

		// Non-member should return false from cache.
		ok, err = cache.IsMember(context.Background(), projID, otherID)
		if err != nil || ok {
			t.Fatalf("non-member IsMember = (%v, %v), want (false, nil)", ok, err)
		}
	})

	t.Run("redis failure falls back to postgres", func(t *testing.T) {
		rdb := newFakeRedisClient()
		rdb.failOp = true
		repo := &fakeProjectRepo{members: []uuid.UUID{memberID}}
		cache := NewRedisMembershipCache(rdb, repo, time.Second, discardLog)

		ok, err := cache.IsMember(context.Background(), projID, memberID)
		if err != nil || !ok {
			t.Fatalf("fallback IsMember = (%v, %v), want (true, nil)", ok, err)
		}
	})

	t.Run("AddMember updates cache", func(t *testing.T) {
		rdb := newFakeRedisClient()
		repo := &fakeProjectRepo{}
		cache := NewRedisMembershipCache(rdb, repo, time.Second, discardLog)

		if err := cache.AddMember(context.Background(), projID, otherID); err != nil {
			t.Fatalf("AddMember failed: %v", err)
		}
		ok, err := cache.IsMember(context.Background(), projID, otherID)
		if err != nil || !ok {
			t.Fatalf("IsMember after AddMember = (%v, %v), want (true, nil)", ok, err)
		}
		if repo.calls != 0 {
			t.Fatalf("repo.calls = %d, want 0", repo.calls)
		}
	})
}
