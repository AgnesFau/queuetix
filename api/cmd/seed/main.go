package main

import (
	"context"
	"fmt"
	"os"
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

func run(args []string) error {
	commands := map[string]func(context.Context) error{"admin": seedAdmin, "events": seedEvents}
	if len(args) != 1 || commands[args[0]] == nil {
		return fmt.Errorf("usage: seed admin|events")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return commands[args[0]](ctx)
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
