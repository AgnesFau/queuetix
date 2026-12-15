package redisclient

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

func New(url, password string) (*redis.Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	if password != "" {
		opts.Password = password
	}
	opts.ContextTimeoutEnabled = true
	return redis.NewClient(opts), nil
}

func Ping(client *redis.Client) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		return client.Ping(ctx).Err()
	}
}
