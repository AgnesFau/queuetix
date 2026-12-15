package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/platform/config"
	"github.com/AgnesFau/queuetix/api/internal/platform/database"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "seed: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 || args[0] != "admin" {
		return fmt.Errorf("usage: seed admin")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return seedAdmin(ctx)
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
