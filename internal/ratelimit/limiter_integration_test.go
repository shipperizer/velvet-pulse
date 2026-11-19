package ratelimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/shipperizer/velvet-pulse/internal/ratelimit"
)

func TestSlidingWindowLimiterRedisIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	redisCtr, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("failed to start redis container: %v", err)
	}
	t.Cleanup(func() {
		if termErr := redisCtr.Terminate(context.Background()); termErr != nil {
			t.Logf("failed to terminate redis container: %v", termErr)
		}
	})

	connStr, err := redisCtr.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("failed to get redis connection string: %v", err)
	}
	opts, err := redis.ParseURL(connStr)
	if err != nil {
		t.Fatalf("failed to parse redis url: %v", err)
	}
	client := redis.NewClient(opts)
	t.Cleanup(func() { _ = client.Close() })

	limiter := ratelimit.NewSlidingWindowLimiter(client, 2*time.Second)

	const limit = 5
	for i := 1; i <= limit; i++ {
		res, err := limiter.Allow(ctx, "it:user:1", limit)
		if err != nil {
			t.Fatalf("Allow %d failed: %v", i, err)
		}
		if !res.Allowed {
			t.Fatalf("request %d should be allowed", i)
		}
	}

	blocked, err := limiter.Allow(ctx, "it:user:1", limit)
	if err != nil {
		t.Fatalf("Allow blocked failed: %v", err)
	}
	if blocked.Allowed {
		t.Fatalf("expected 6th request to be rate limited")
	}
}
