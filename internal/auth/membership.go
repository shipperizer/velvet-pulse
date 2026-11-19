package auth

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/shipperizer/velvet-pulse/internal/domain"
)

const (
	membershipKeyPrefix = "project:members:"
	membershipCacheTTL  = 15 * time.Minute
)

// RedisMembershipCache caches project member UUIDs in Redis sets with DB fallback.
type RedisMembershipCache struct {
	client  redis.Cmdable
	repo    domain.ProjectRepository
	timeout time.Duration
	log     *zap.Logger
}

// NewRedisMembershipCache creates a RedisMembershipCache backed by client and repo.
func NewRedisMembershipCache(client redis.Cmdable, repo domain.ProjectRepository, timeout time.Duration, log *zap.Logger) *RedisMembershipCache {
	return &RedisMembershipCache{
		client:  client,
		repo:    repo,
		timeout: timeout,
		log:     log,
	}
}

// IsMember checks if userID belongs to projectID using Redis first and falling back to PostgreSQL on miss.
func (c *RedisMembershipCache) IsMember(ctx context.Context, projectID, userID uuid.UUID) (bool, error) {
	key := membershipKeyPrefix + projectID.String()

	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	pipe := c.client.Pipeline()
	existsCmd := pipe.Exists(opCtx, key)
	memberCmd := pipe.SIsMember(opCtx, key, userID.String())
	_, redisErr := pipe.Exec(opCtx)
	cancel()

	if redisErr == nil && existsCmd.Val() > 0 {
		return memberCmd.Val(), nil
	}
	if redisErr != nil && c.log != nil {
		c.log.Warn("redis membership check failed, falling back to postgres", zap.Error(redisErr))
	}

	members, err := c.repo.ListProjectMemberIDs(ctx, projectID)
	if err != nil {
		return false, fmt.Errorf("failed to load project members: %w", err)
	}

	if redisErr == nil && len(members) > 0 {
		values := make([]any, 0, len(members))
		for _, id := range members {
			values = append(values, id.String())
		}
		popCtx, popCancel := context.WithTimeout(ctx, c.timeout)
		popPipe := c.client.Pipeline()
		popPipe.SAdd(popCtx, key, values...)
		popPipe.Expire(popCtx, key, membershipCacheTTL)
		if _, popErr := popPipe.Exec(popCtx); popErr != nil && c.log != nil {
			c.log.Warn("failed to populate project membership cache", zap.Error(popErr))
		}
		popCancel()
	}

	return slices.Contains(members, userID), nil
}

// AddMember adds userID to the cached Redis set for projectID.
func (c *RedisMembershipCache) AddMember(ctx context.Context, projectID, userID uuid.UUID) error {
	key := membershipKeyPrefix + projectID.String()
	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	pipe := c.client.Pipeline()
	pipe.SAdd(opCtx, key, userID.String())
	pipe.Expire(opCtx, key, membershipCacheTTL)
	if _, err := pipe.Exec(opCtx); err != nil {
		return fmt.Errorf("failed to update membership cache: %v", err)
	}
	return nil
}
