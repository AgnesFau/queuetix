package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/event"
	"github.com/AgnesFau/queuetix/api/internal/platform/config"
	"github.com/AgnesFau/queuetix/api/internal/platform/database"
	"github.com/AgnesFau/queuetix/api/internal/platform/jobqueue"
	"github.com/AgnesFau/queuetix/api/internal/platform/logger"
	"github.com/AgnesFau/queuetix/api/internal/platform/mailer"
	"github.com/AgnesFau/queuetix/api/internal/platform/redisclient"
	"github.com/AgnesFau/queuetix/api/internal/platform/worker"
	"github.com/AgnesFau/queuetix/api/internal/queue"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

const (
	shutdownGrace = 8 * time.Second
	sweepInterval = time.Second
	emailInterval = time.Second
	admitInterval = 200 * time.Millisecond
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "worker: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadWorker()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	level := slog.LevelInfo
	if cfg.AppEnv == config.EnvDevelopment {
		level = slog.LevelDebug
	}
	log := logger.New(os.Stdout, level)
	slog.SetDefault(log)

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	redisclient.UseLogger(log)
	rdb, err := redisclient.New(cfg.RedisURL, cfg.RedisPassword)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	smtp, err := mailer.New(mailer.Config{
		Addr: cfg.SMTPAddr, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.MailFrom,
	})
	if err != nil {
		return err
	}
	emails := jobqueue.New(rdb, jobqueue.TicketEmails)
	emailer := ticket.NewEmailer(ticket.NewRepo(pool), ticket.NewSigner(cfg.TicketSecret), smtp, cfg.PublicURL)
	stock := booking.NewStock(rdb)
	orders := booking.NewService(booking.NewRepo(pool), stock, ticket.Issuer{}, emails)
	admitter := queue.NewAdmitter(event.NewService(event.NewRepo(pool), stock), rdb)

	log.Info("worker started", "env", cfg.AppEnv)
	worker.Run(ctx, log, shutdownGrace,
		worker.Job{Name: "admit-buyers", Every: admitInterval, Run: admitter.Run},
		worker.Job{Name: "sweep-holds", Every: sweepInterval, Run: orders.SweepHolds},
		worker.Job{Name: "send-ticket-emails", Every: emailInterval, Run: func(ctx context.Context) (bool, error) {
			return emails.Process(ctx, emailer.SendTickets)
		}},
	)
	log.Info("worker stopped")
	return nil
}
