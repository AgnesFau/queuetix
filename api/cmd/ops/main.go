package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/payment"
	"github.com/AgnesFau/queuetix/api/internal/platform/config"
	"github.com/AgnesFau/queuetix/api/internal/platform/database"
	"github.com/AgnesFau/queuetix/api/internal/platform/redisclient"
	"github.com/AgnesFau/queuetix/api/internal/stats"
)

const settle = 2 * time.Second

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "ops: %v\n", err)
		os.Exit(1)
	}
}

const usage = "usage:\n  ops reconcile-fix <event slug or id>\n  ops mock-pay <order id> [status]   (status: %s; default settlement)"

func run(args []string) error {
	statuses := payment.MockStatuses()
	switch {
	case len(args) == 2 && args[0] == "reconcile-fix" && args[1] != "":
		return reconcileFix(args[1])
	case (len(args) == 2 || len(args) == 3) && args[0] == "mock-pay" && args[1] != "":
		status := "settlement"
		if len(args) == 3 {
			status = args[2]
		}
		if !slices.Contains(statuses, status) {
			return fmt.Errorf(usage, strings.Join(statuses, ", "))
		}
		return mockPay(args[1], status)
	default:
		return fmt.Errorf(usage, strings.Join(statuses, ", "))
	}
}

func mockPay(orderID, status string) error {
	cfg, err := config.LoadMockPay()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	code, reply, err := payment.NewSimulator(payment.NewRepo(pool), cfg.MockPaymentKey, cfg.WebhookURL).Send(ctx, orderID, status)
	if err != nil {
		return err
	}
	fmt.Printf("sent %s for order %s: %d %s\n", status, orderID, code, reply)
	if code != 200 {
		return fmt.Errorf("webhook answered %d", code)
	}
	return nil
}

func reconcileFix(event string) error {
	cfg, err := config.LoadSeedEvents()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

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

	log := slog.New(slog.DiscardHandler)
	reconciler := stats.NewReconciler(stats.NewRepo(pool), rdb, log)
	result, err := stats.NewFixer(reconciler, booking.NewStock(rdb), stats.Wait(settle)).Fix(ctx, event)
	for _, d := range result.Fixed {
		fmt.Printf("fixed    %s / %s: redis %s -> %d (quota %d, sold %d, pending %d)\n",
			d.EventSlug, d.CategoryName, redisValue(d), max(0, d.Available()), d.Quota, d.Sold, d.Pending)
	}
	for _, d := range result.Skipped {
		fmt.Printf("skipped  %s / %s: drift %d is still moving, run again when the sale is quiet\n", d.EventSlug, d.CategoryName, d.Diff())
	}
	if err != nil {
		return err
	}
	if len(result.Fixed) == 0 && len(result.Skipped) == 0 {
		fmt.Println("stock already matches postgres, nothing to fix")
	}
	if len(result.Skipped) > 0 {
		return fmt.Errorf("%d categories not fixed", len(result.Skipped))
	}
	return nil
}

func redisValue(d stats.Drift) string {
	if d.Missing {
		return "missing"
	}
	return fmt.Sprint(d.Redis)
}
