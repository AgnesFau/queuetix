package stats_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/jobqueue"
	"github.com/AgnesFau/queuetix/api/internal/platform/metrics"
	"github.com/AgnesFau/queuetix/api/internal/stats"
	"github.com/AgnesFau/queuetix/api/internal/testshop"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

func TestReconcile(t *testing.T) {
	tests := []struct {
		name      string
		tamper    func(s *testshop.Shop, key string)
		wantDiff  int
		wantLog   string
		wantError bool
	}{
		{name: "in sync", tamper: func(*testshop.Shop, string) {}, wantDiff: 0},
		{name: "redis has too much", tamper: func(s *testshop.Shop, key string) { s.Redis.Set(context.Background(), key, 9, 0) }, wantDiff: 2, wantLog: "stock drift"},
		{name: "redis has too little", tamper: func(s *testshop.Shop, key string) { s.Redis.Set(context.Background(), key, 6, 0) }, wantDiff: -1, wantLog: "stock drift"},
		{name: "stock missing", tamper: func(s *testshop.Shop, key string) { s.Redis.Del(context.Background(), key) }, wantDiff: -7, wantLog: "stock missing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shop := testshop.New(t, 100_000, 10)
			orders := booking.NewService(booking.NewRepo(shop.Pool), shop.Stock, ticket.Issuer{}, jobqueue.New(shop.Redis, jobqueue.TicketEmails))
			shop.Order(orders, shop.User(), 3)
			tt.tamper(shop, booking.StockKey(shop.Event.ID, shop.Category.ID))

			var logs bytes.Buffer
			r := stats.NewReconciler(stats.NewRepo(shop.Pool), shop.Redis, slog.New(slog.NewJSONHandler(&logs, nil)))
			reg := metrics.NewRegistry(nil)
			r.Register(reg)
			if _, err := r.Run(t.Context()); err != nil {
				t.Fatal(err)
			}

			rec := httptest.NewRecorder()
			reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
			want := `queuetix_stock_drift{event="` + shop.Event.Slug + `",category="VIP"} ` + strconv.Itoa(tt.wantDiff) + "\n"
			if !strings.Contains(rec.Body.String(), want) {
				t.Fatalf("missing %q in:\n%s", want, rec.Body.String())
			}
			if tt.wantLog == "" && logs.Len() > 0 {
				t.Fatalf("unexpected log: %s", logs.String())
			}
			if !strings.Contains(logs.String(), tt.wantLog) {
				t.Fatalf("log %q missing: %s", tt.wantLog, logs.String())
			}
		})
	}
}

func TestReconcileOneEvent(t *testing.T) {
	shop := testshop.New(t, 100_000, 10)
	r := stats.NewReconciler(stats.NewRepo(shop.Pool), shop.Redis, slog.New(slog.DiscardHandler))

	drifts, err := r.Check(t.Context(), shop.Event.ID)
	if err != nil || len(drifts) != 1 || drifts[0].Diff() != 0 || drifts[0].Available() != 10 {
		t.Fatalf("drifts = %+v, err = %v", drifts, err)
	}
	drifts, err = r.Check(t.Context(), "01900000-0000-7000-8000-000000000000")
	if err != nil || len(drifts) != 0 {
		t.Fatalf("other event: drifts = %+v, err = %v", drifts, err)
	}
}
