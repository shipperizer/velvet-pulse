package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/shipperizer/velvet-pulse/internal/domain"
)

const (
	planKeyPrefix = "project:plan:"
	planCacheTTL  = 5 * time.Minute
)

type cachedPlan struct {
	Name                   string `json:"name"`
	MaxRunningSandboxes    int32  `json:"max_running_sandboxes"`
	ProjectRateLimitPerMin int64  `json:"project_rate_limit_per_min"`
	UserRateLimitPerMin    int64  `json:"user_rate_limit_per_min"`
}

// RedisPlanCache caches project plan limits in Redis with PostgreSQL fallback.
type RedisPlanCache struct {
	client  redis.Cmdable
	repo    domain.PlanRepository
	timeout time.Duration
	log     *zap.Logger
}

// NewRedisPlanCache creates a RedisPlanCache backed by client and repo.
func NewRedisPlanCache(client redis.Cmdable, repo domain.PlanRepository, timeout time.Duration, log *zap.Logger) *RedisPlanCache {
	return &RedisPlanCache{
		client:  client,
		repo:    repo,
		timeout: timeout,
		log:     log,
	}
}

// GetProjectPlan returns the plan for projectID from Redis, falling back to PostgreSQL on miss.
func (c *RedisPlanCache) GetProjectPlan(ctx context.Context, projectID uuid.UUID) (domain.Plan, error) {
	key := planKeyPrefix + projectID.String()

	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	raw, redisErr := c.client.Get(opCtx, key).Bytes()
	cancel()

	if redisErr == nil {
		var cp cachedPlan
		if unmarshalErr := json.Unmarshal(raw, &cp); unmarshalErr == nil {
			return domain.Plan{
				Name:                   cp.Name,
				MaxRunningSandboxes:    cp.MaxRunningSandboxes,
				ProjectRateLimitPerMin: cp.ProjectRateLimitPerMin,
				UserRateLimitPerMin:    cp.UserRateLimitPerMin,
			}, nil
		}
	} else if !errors.Is(redisErr, redis.Nil) && c.log != nil {
		c.log.Warn("redis plan lookup failed, falling back to postgres", zap.Error(redisErr))
	}

	plan, err := c.repo.GetProjectPlan(ctx, projectID)
	if err != nil {
		return domain.Plan{}, fmt.Errorf("failed to load project plan: %w", err)
	}

	if redisErr == nil || errors.Is(redisErr, redis.Nil) {
		if setErr := c.SetProjectPlan(ctx, projectID, plan); setErr != nil && c.log != nil {
			c.log.Warn("failed to populate project plan cache", zap.Error(setErr))
		}
	}

	return plan, nil
}

// SetProjectPlan stores plan limits for projectID in Redis.
func (c *RedisPlanCache) SetProjectPlan(ctx context.Context, projectID uuid.UUID, plan domain.Plan) error {
	raw, err := json.Marshal(cachedPlan{
		Name:                   plan.Name,
		MaxRunningSandboxes:    plan.MaxRunningSandboxes,
		ProjectRateLimitPerMin: plan.ProjectRateLimitPerMin,
		UserRateLimitPerMin:    plan.UserRateLimitPerMin,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal project plan: %v", err)
	}

	key := planKeyPrefix + projectID.String()
	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	if err := c.client.Set(opCtx, key, raw, planCacheTTL).Err(); err != nil {
		return fmt.Errorf("failed to update project plan cache: %v", err)
	}
	return nil
}
