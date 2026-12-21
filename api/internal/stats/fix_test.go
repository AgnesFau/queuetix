package stats_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/jobqueue"
	"github.com/AgnesFau/queuetix/api/internal/stats"
	"github.com/AgnesFau/queuetix/api/internal/testshop"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

func TestFix(t *testing.T) {
	noWait := func(context.Context) error { return nil }
	tests := []struct {
		name        string
		ref         func(s *testshop.Shop) string
		tamper      func(s *testshop.Shop, key string)
		between     func(s *testshop.Shop, key string)
		wantFixed   int
		wantSkipped int
		wantStock   int
		wantErr     bool
	}{
		{name: "in sync does nothing", wantStock: 7},
		{
			name:      "drift fixed by slug",
			tamper:    func(s *testshop.Shop, key string) { s.Redis.Set(context.Background(), key, 9, 0) },
			wantFixed: 1, wantStock: 7,
		},
		{
			name:      "drift fixed by id",
			ref:       func(s *testshop.Shop) string { return s.Event.ID },
			tamper:    func(s *testshop.Shop, key string) { s.Redis.Set(context.Background(), key, 2, 0) },
			wantFixed: 1, wantStock: 7,
		},
		{
			name:      "missing stock restored",
			tamper:    func(s *testshop.Shop, key string) { s.Redis.Del(context.Background(), key) },
			wantFixed: 1, wantStock: 7,
		},
		{
			name:        "drift that moved between checks is skipped",
			tamper:      func(s *testshop.Shop, key string) { s.Redis.Set(context.Background(), key, 9, 0) },
			between:     func(s *testshop.Shop, key string) { s.Redis.Set(context.Background(), key, 8, 0) },
			wantSkipped: 1, wantStock: 8,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shop := testshop.New(t, 100_000, 10)
			orders := booking.NewService(booking.NewRepo(shop.Pool), shop.Stock, ticket.Issuer{}, jobqueue.New(shop.Redis, jobqueue.TicketEmails))
			shop.Order(orders, shop.User(), 3)
			key := booking.StockKey(shop.Event.ID, shop.Category.ID)
			if tt.tamper != nil {
				tt.tamper(shop, key)
			}
			wait := noWait
			if tt.between != nil {
				wait = func(context.Context) error { tt.between(shop, key); return nil }
			}
			ref := shop.Event.Slug
			if tt.ref != nil {
				ref = tt.ref(shop)
			}

			r := stats.NewReconciler(stats.NewRepo(shop.Pool), shop.Redis, slog.New(slog.DiscardHandler))
			result, err := stats.NewFixer(r, shop.Stock, wait).Fix(t.Context(), ref)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Fixed) != tt.wantFixed || len(result.Skipped) != tt.wantSkipped {
				t.Fatalf("fixed = %d, skipped = %d", len(result.Fixed), len(result.Skipped))
			}
			shop.WantStock(tt.wantStock)

			drifts, err := r.Check(t.Context(), shop.Event.ID)
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantSkipped == 0 && drifts[0].Diff() != 0 {
				t.Fatalf("drift after fix = %d", drifts[0].Diff())
			}
		})
	}
}

func TestFixUnknownEvent(t *testing.T) {
	shop := testshop.New(t, 100_000, 10)
	r := stats.NewReconciler(stats.NewRepo(shop.Pool), shop.Redis, slog.New(slog.DiscardHandler))
	_, err := stats.NewFixer(r, shop.Stock, func(context.Context) error { return nil }).Fix(t.Context(), "nope")
	if err == nil {
		t.Fatal("no error")
	}
}

func TestResyncRefusesChangedStock(t *testing.T) {
	shop := testshop.New(t, 100_000, 10)
	from := 3
	err := shop.Stock.Resync(t.Context(), shop.Event.ID, []booking.Resync{{CategoryID: shop.Category.ID, From: &from, To: 5}})
	if !errors.Is(err, booking.ErrStockChanged) {
		t.Fatalf("err = %v", err)
	}
	shop.WantStock(10)
}
