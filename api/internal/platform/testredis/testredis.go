package testredis

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/platform/redisclient"
)

const URLEnv = "TEST_REDIS_URL"

func New(t *testing.T) *redis.Client {
	t.Helper()
	url := os.Getenv(URLEnv)
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s is required in CI", URLEnv)
		}
		t.Skipf("%s is not set, use make test", URLEnv)
	}
	rdb, err := redisclient.New(url, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdb.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("connect to %s: %v", URLEnv, err)
	}
	return rdb
}
