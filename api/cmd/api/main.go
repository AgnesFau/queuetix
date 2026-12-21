package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/event"
	"github.com/AgnesFau/queuetix/api/internal/payment"
	"github.com/AgnesFau/queuetix/api/internal/platform/config"
	"github.com/AgnesFau/queuetix/api/internal/platform/database"
	"github.com/AgnesFau/queuetix/api/internal/platform/idempotency"
	"github.com/AgnesFau/queuetix/api/internal/platform/jobqueue"
	"github.com/AgnesFau/queuetix/api/internal/platform/logger"
	"github.com/AgnesFau/queuetix/api/internal/platform/metrics"
	"github.com/AgnesFau/queuetix/api/internal/platform/middleware"
	"github.com/AgnesFau/queuetix/api/internal/platform/ratelimit"
	"github.com/AgnesFau/queuetix/api/internal/platform/redisclient"
	"github.com/AgnesFau/queuetix/api/internal/queue"
	"github.com/AgnesFau/queuetix/api/internal/server"
	"github.com/AgnesFau/queuetix/api/internal/stats"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "api: %v\n", err)
		os.Exit(1)
	}

	level := slog.LevelInfo
	if cfg.AppEnv == config.EnvDevelopment {
		level = slog.LevelDebug
	} else {
		gin.SetMode(gin.ReleaseMode)
	}
	log := logger.New(os.Stdout, level)
	slog.SetDefault(log)

	pool, err := database.NewPool(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Error("postgres setup failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	redisclient.UseLogger(log)
	rdb, err := redisclient.New(cfg.RedisURL, cfg.RedisPassword)
	if err != nil {
		log.Error("redis setup failed", "err", err)
		os.Exit(1)
	}
	defer func() { _ = rdb.Close() }()

	addr := fmt.Sprintf(":%d", cfg.HTTPPort)
	router, err := server.NewRouter(log, cfg.TrustedProxies,
		server.HealthCheck{Name: "postgres", Check: pool.Ping},
		server.HealthCheck{Name: "redis", Check: redisclient.Ping(rdb)},
	)
	if err != nil {
		log.Error("router setup failed", "err", err)
		os.Exit(1)
	}
	reg := metrics.NewRegistry(log)
	router.Use(middleware.Metrics(reg), middleware.CORS(cfg.CORSOrigins))

	tokens := auth.NewTokenIssuer(cfg.JWTSecret)
	authService, err := auth.NewService(auth.NewRepo(pool), tokens)
	if err != nil {
		log.Error("auth setup failed", "err", err)
		os.Exit(1)
	}
	google := auth.NewGoogle(auth.GoogleConfig{
		ClientID:     cfg.GoogleClientID,
		ClientSecret: cfg.GoogleClientSecret,
		RedirectURL:  cfg.GoogleRedirectURL,
	})
	if google == nil {
		log.Warn("google login is disabled, GOOGLE_CLIENT_ID is not set")
	}
	auth.NewHandler(authService, google).Routes(router)

	requireUser := auth.RequireUser(tokens)
	stock := booking.NewStock(rdb)
	eventService := event.NewService(event.NewRepo(pool), stock)
	events := event.NewHandler(eventService)
	events.PublicRoutes(router)
	admin := router.Group("/admin", requireUser, auth.RequireAdmin())
	events.AdminRoutes(admin)
	stats.NewHandler(stats.NewService(stats.NewRepo(pool), rdb)).AdminRoutes(admin)

	currentUser := func(c *gin.Context) string { return auth.CurrentUser(c).UserID }
	limit := ratelimit.New(rdb, ratelimit.Rules{
		ratelimit.RouteKey(http.MethodPost, "/queue/:event/join"):  {Limit: 3, Window: 10 * time.Second},
		ratelimit.RouteKey(http.MethodGet, "/queue/:event/status"): {Limit: 6, Window: 10 * time.Second},
		ratelimit.RouteKey(http.MethodPost, "/orders"):             {Limit: 5, Window: 10 * time.Second},
		ratelimit.RouteKey(http.MethodPost, "/orders/:id/pay"):     {Limit: 5, Window: 10 * time.Second},
	}, currentUser).Middleware()

	queue.NewHandler(queue.NewService(eventService, rdb)).Routes(router, requireUser, limit)

	orders := booking.NewService(booking.NewRepo(pool), stock, ticket.Issuer{}, jobqueue.New(rdb, jobqueue.TicketEmails))
	booking.NewHandler(orders).
		Routes(router, requireUser, limit, idempotency.Middleware(rdb, currentUser), queue.NewAdmissions(rdb).Require(), events.RequireOpenSale())

	var provider payment.PaymentProvider
	if cfg.PaymentProvider == config.PaymentMock {
		log.Warn("payments use the mock provider: orders are paid by signed notifications made with MOCK_PAYMENT_KEY, not by Midtrans")
		provider = payment.NewMock(cfg.MockPaymentKey)
	} else if cfg.MidtransServerKey == "" {
		log.Warn("payments are disabled, MIDTRANS_SERVER_KEY is not set")
	} else {
		provider = payment.NewMidtrans(payment.MidtransConfig{
			ServerKey: cfg.MidtransServerKey,
			ClientKey: cfg.MidtransClientKey,
			SnapURL:   cfg.MidtransSnapURL,
		})
	}
	payment.NewHandler(payment.NewService(payment.NewRepo(pool), orders, rdb, provider, cfg.PublicURL)).Routes(router, requireUser, limit)
	tickets := ticket.NewHandler(ticket.NewService(ticket.NewRepo(pool), ticket.NewSigner(cfg.TicketSecret)))
	tickets.Routes(router, requireUser)
	tickets.StaffRoutes(router.Group("/", requireUser, auth.RequireAdmin()))

	srv := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}

	metricsSrv := metrics.NewServer(cfg.MetricsPort, reg)
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrics listen failed", "err", err)
			os.Exit(1)
		}
	}()

	go func() {
		log.Info("api listening", "addr", addr, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("listen failed", "err", err)
			os.Exit(1)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown failed", "err", err)
	}
	if err := metricsSrv.Shutdown(shutdownCtx); err != nil {
		log.Error("metrics shutdown failed", "err", err)
	}
	log.Info("api stopped")
}
