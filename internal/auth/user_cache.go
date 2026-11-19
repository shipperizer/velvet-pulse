package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/shipperizer/velvet-pulse/internal/domain"
)

const (
	userSubKeyPrefix = "user:sub:"
	userCacheTTL     = 15 * time.Minute
)

// RedisUserCache caches sub -> user_id UUID mappings in Redis with PostgreSQL fallback.
type RedisUserCache struct {
	client  redis.Cmdable
	repo    UserProvisioner
	timeout time.Duration
	log     *zap.Logger
}

// NewRedisUserCache creates a RedisUserCache backed by client and repo.
func NewRedisUserCache(client redis.Cmdable, repo UserProvisioner, timeout time.Duration, log *zap.Logger) *RedisUserCache {
	return &RedisUserCache{
		client:  client,
		repo:    repo,
		timeout: timeout,
		log:     log,
	}
}

// UpsertUserBySub resolves sub from Redis when cached, falling back to repo on miss or Redis error.
func (c *RedisUserCache) UpsertUserBySub(ctx context.Context, sub string) (domain.User, error) {
	key := userSubKeyPrefix + sub

	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	raw, redisErr := c.client.Get(opCtx, key).Result()
	cancel()

	if redisErr == nil {
		if id, parseErr := uuid.Parse(raw); parseErr == nil && id != uuid.Nil {
			return domain.User{ID: id, Sub: sub}, nil
		}
	} else if !errors.Is(redisErr, redis.Nil) && c.log != nil {
		c.log.Warn("redis user lookup failed, falling back to postgres", zap.Error(redisErr))
	}

	user, err := c.repo.UpsertUserBySub(ctx, sub)
	if err != nil {
		return domain.User{}, fmt.Errorf("failed to resolve user: %w", err)
	}

	if redisErr == nil || errors.Is(redisErr, redis.Nil) {
		setCtx, setCancel := context.WithTimeout(ctx, c.timeout)
		if setErr := c.client.Set(setCtx, key, user.ID.String(), userCacheTTL).Err(); setErr != nil && c.log != nil {
			c.log.Warn("failed to populate user cache", zap.Error(setErr))
		}
		setCancel()
	}

	return user, nil
}
