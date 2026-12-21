package stats_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/jobqueue"
	"github.com/AgnesFau/queuetix/api/internal/platform/metrics"
	"github.com/AgnesFau/queuetix/api/internal/queue"
	"github.com/AgnesFau/queuetix/api/internal/stats"
	"github.com/AgnesFau/queuetix/api/internal/testshop"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

func TestBusinessMetrics(t *testing.T) {
	shop := testshop.New(t, 100_000, 10)
	ctx := context.Background()
	orders := booking.NewService(booking.NewRepo(shop.Pool), shop.Stock, ticket.Issuer{}, jobqueue.New(shop.Redis, jobqueue.TicketEmails))

	shop.Order(orders, shop.User(), 3)
	cancelled := shop.Order(orders, shop.User(), 2)
	if _, err := orders.Cancel(ctx, cancelled.UserID, cancelled.ID); err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"a", "b", "c", "d"} {
		shop.Redis.ZAdd(ctx, queue.QueueKey(shop.Event.ID), redis.Z{Member: user})
	}
	shop.Redis.Set(ctx, queue.StateKey(shop.Event.ID), "PAUSED", 0)

	reg := metrics.NewRegistry(nil)
	stats.NewCollector(stats.NewRepo(shop.Pool), shop.Redis).Register(reg)
	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	out := rec.Body.String()

	slug := shop.Event.Slug
	tests := []struct {
		name string
		want string
	}{
		{"queue length", `queuetix_queue_length{event="` + slug + `"} 4`},
		{"queue state", `queuetix_queue_state{event="` + slug + `",state="PAUSED"} 1`},
		{"other states zero", `queuetix_queue_state{event="` + slug + `",state="OPEN"} 0`},
		{"stock left", `queuetix_stock_remaining{event="` + slug + `",category="VIP"} 7`},
		{"active holds", `queuetix_holds_active{event="` + slug + `"} 1`},
		{"pending orders", `queuetix_orders{event="` + slug + `",status="PENDING"} 1`},
		{"cancelled orders", `queuetix_orders{event="` + slug + `",status="CANCELLED"} 1`},
		{"statuses without orders", `queuetix_orders{event="` + slug + `",status="PAID"} 0`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(out, tt.want+"\n") {
				t.Fatalf("missing %q in:\n%s", tt.want, out)
			}
		})
	}
}

func TestBusinessMetricsSkipDrafts(t *testing.T) {
	shop := testshop.New(t, 100_000, 10)
	shop.Exec(`UPDATE events SET status = 'DRAFT' WHERE id = $1`, shop.Event.ID)

	reg := metrics.NewRegistry(nil)
	stats.NewCollector(stats.NewRepo(shop.Pool), shop.Redis).Register(reg)
	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if strings.Contains(rec.Body.String(), shop.Event.Slug) {
		t.Fatalf("draft event exported:\n%s", rec.Body.String())
	}
}
