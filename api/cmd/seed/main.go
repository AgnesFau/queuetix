package main

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/event"
	"github.com/AgnesFau/queuetix/api/internal/platform/config"
	"github.com/AgnesFau/queuetix/api/internal/platform/database"
	"github.com/AgnesFau/queuetix/api/internal/platform/redisclient"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "seed: %v\n", err)
		os.Exit(1)
	}
}

const usage = "usage: seed admin | seed events | seed users <count> [token lifetime, default 2h]"

func run(args []string) error {
	if len(args) >= 1 && args[0] == "users" {
		return seedUsers(args[1:])
	}
	commands := map[string]func(context.Context) error{"admin": seedAdmin, "events": seedEvents}
	if len(args) != 1 || commands[args[0]] == nil {
		return errors.New(usage)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return commands[args[0]](ctx)
}

func seedUsers(args []string) error {
	if len(args) < 1 || len(args) > 2 {
		return errors.New(usage)
	}
	count, err := strconv.Atoi(args[0])
	if err != nil {
		return fmt.Errorf("count %q is not a number", args[0])
	}
	ttl := 2 * time.Hour
	if len(args) == 2 {
		if ttl, err = time.ParseDuration(args[1]); err != nil {
			return fmt.Errorf("token lifetime %q: %w", args[1], err)
		}
	}
	cfg, err := config.LoadSeedUsers()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	users, err := auth.SeedLoadTestUsers(ctx, auth.NewRepo(pool), auth.NewTokenIssuer(cfg.JWTSecret), count, ttl)
	if err != nil {
		return err
	}
	out := csv.NewWriter(os.Stdout)
	if err := out.Write([]string{"user_id", "email", "access_token"}); err != nil {
		return fmt.Errorf("write csv: %w", err)
	}
	for _, u := range users {
		if err := out.Write([]string{u.ID, u.Email, u.Token}); err != nil {
			return fmt.Errorf("write csv: %w", err)
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return fmt.Errorf("write csv: %w", err)
	}
	fmt.Fprintf(os.Stderr, "%d load test users ready, tokens valid for %s\n", len(users), ttl)
	return nil
}

func seedAdmin(ctx context.Context) error {
	cfg, err := config.LoadSeedAdmin()
	if err != nil {
		return err
	}
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	user, err := auth.SeedAdmin(ctx, auth.NewRepo(pool), auth.RegisterInput{
		Email:    cfg.Email,
		Password: cfg.Password,
		Name:     cfg.Name,
	})
	if err != nil {
		return err
	}
	fmt.Printf("admin ready: %s\n", user.Email)
	return nil
}

func seedEvents(ctx context.Context) error {
	cfg, err := config.LoadSeedEvents()
	if err != nil {
		return err
	}
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	rdb, err := redisclient.New(cfg.RedisURL, cfg.RedisPassword)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	events, err := event.NewService(event.NewRepo(pool), booking.NewStock(rdb)).SeedDemo(ctx, time.Now())
	if err != nil {
		return err
	}
	for _, e := range events {
		fmt.Printf("event ready: %s (sale opens %s)\n", e.Slug, e.SaleOpensAt.Format(time.RFC3339))
	}
	return nil
}
