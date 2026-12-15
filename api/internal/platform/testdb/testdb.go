package testdb

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const URLEnv = "TEST_DATABASE_URL"

func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := NewEmpty(t)
	for _, file := range MigrationFiles(t, ".up.sql") {
		Exec(t, pool, file)
	}
	return pool
}

func NewEmpty(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv(URLEnv)
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s is required in CI", URLEnv)
		}
		t.Skipf("%s is not set, use make test", URLEnv)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	name := "test_" + strings.ToLower(rand.Text())
	admin(ctx, t, url, "CREATE DATABASE "+name)

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse %s: %v", URLEnv, err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		admin(ctx, t, url, "DROP DATABASE "+name+" WITH (FORCE)")
	})
	return pool
}

func MigrationFiles(t *testing.T, suffix string) []string {
	t.Helper()
	_, self, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate migrations")
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(self), "..", "..", "..", "migrations", "*"+suffix))
	if err != nil || len(files) == 0 {
		t.Fatalf("no %s migrations found: %v", suffix, err)
	}
	slices.Sort(files)
	return files
}

func Exec(t *testing.T, pool *pgxpool.Pool, file string) {
	t.Helper()
	sql, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	if strings.TrimSpace(string(sql)) == "" {
		return
	}
	if _, err := pool.Exec(context.Background(), string(sql), pgx.QueryExecModeSimpleProtocol); err != nil {
		t.Fatalf("apply %s: %v", filepath.Base(file), err)
	}
}

func admin(ctx context.Context, t *testing.T, url, sql string) {
	t.Helper()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect to %s: %v", URLEnv, err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}
