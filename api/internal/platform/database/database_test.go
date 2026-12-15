package database

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestNewPoolInvalidURL(t *testing.T) {
	_, err := NewPool(context.Background(), "postgres://user:s3cret@localhost:notaport/db")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("error leaks password: %v", err)
	}
}

func TestNewPoolIsLazyAndPingFailsWhenUnreachable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := NewPool(ctx, "postgres://user:pass@127.0.0.1:1/db?sslmode=disable")
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err == nil {
		t.Fatal("expected ping error, got nil")
	}
}
