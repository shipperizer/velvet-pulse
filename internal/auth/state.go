package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const stateKeyPrefix = "oauth:state:"

// RedisStateStore stores one-time OAuth2 state tokens in Redis.
type RedisStateStore struct {
	client  redis.Cmdable
	timeout time.Duration
}

// NewRedisStateStore constructs a RedisStateStore with the given client and per-operation timeout.
func NewRedisStateStore(client redis.Cmdable, timeout time.Duration) *RedisStateStore {
	return &RedisStateStore{
		client:  client,
		timeout: timeout,
	}
}

// Save stores a state token in Redis with the specified TTL.
func (s *RedisStateStore) Save(ctx context.Context, state string, ttl time.Duration) error {
	opCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	if err := s.client.Set(opCtx, stateKeyPrefix+state, "1", ttl).Err(); err != nil {
		return fmt.Errorf("failed to store oauth state: %v", err)
	}
	return nil
}

// Consume atomically reads and deletes a state token from Redis.
// It returns false with a nil error when the state does not exist or has expired.
func (s *RedisStateStore) Consume(ctx context.Context, state string) (bool, error) {
	opCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	_, err := s.client.GetDel(opCtx, stateKeyPrefix+state).Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to consume oauth state: %v", err)
	}
	return true, nil
}
