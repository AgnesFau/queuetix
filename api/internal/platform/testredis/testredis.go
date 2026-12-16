package testredis

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/platform/redisclient"
)

const (
	URLEnv = "TEST_REDIS_URL"

	firstTestDB  = 1
	lastTestDB   = 15
	lockTTL      = 2 * time.Minute
	claimTimeout = 3 * time.Minute
)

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
	return claimDatabase(t, rdb, url)
}

func claimDatabase(t *testing.T, locks *redis.Client, url string) *redis.Client {
	t.Helper()
	opts, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), claimTimeout)
	defer cancel()
	for {
		for db := firstTestDB; db <= lastTestDB; db++ {
			lock := fmt.Sprintf("testredis:%d", db)
			ok, err := locks.SetNX(ctx, lock, "1", lockTTL).Result()
			if err != nil {
				t.Fatalf("claim a redis database: %v", err)
			}
			if !ok {
				continue
			}
			opts.DB = db
			rdb := redis.NewClient(opts)
			t.Cleanup(func() {
				_ = rdb.Close()
				_ = locks.Del(context.Background(), lock).Err()
			})
			if err := rdb.FlushDB(ctx).Err(); err != nil {
				t.Fatalf("empty redis database %d: %v", db, err)
			}
			return rdb
		}
		time.Sleep(50 * time.Millisecond)
	}
}
