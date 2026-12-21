package stats_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/jobqueue"
	"github.com/AgnesFau/queuetix/api/internal/queue"
	"github.com/AgnesFau/queuetix/api/internal/server"
	"github.com/AgnesFau/queuetix/api/internal/stats"
	"github.com/AgnesFau/queuetix/api/internal/testshop"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

type statsBody struct {
	Categories []struct {
		Name      string `json:"name"`
		Quota     int    `json:"quota"`
		Sold      int    `json:"sold"`
		Pending   int    `json:"pending"`
		Available *int   `json:"available"`
		Revenue   int64  `json:"revenue"`
	} `json:"categories"`
	Totals struct {
		Quota, Sold, Pending, Available int
		Revenue                         int64
	} `json:"totals"`
	Orders map[string]int `json:"orders"`
	Queue  struct {
		Waiting     int    `json:"waiting"`
		State       string `json:"state"`
		HoldsActive int    `json:"holds_active"`
	} `json:"queue"`
}

func TestEventStats(t *testing.T) {
	shop := testshop.New(t, 100_000, 10)
	ctx := context.Background()
	orders := booking.NewService(booking.NewRepo(shop.Pool), shop.Stock, ticket.Issuer{}, jobqueue.New(shop.Redis, jobqueue.TicketEmails))
	shop.Order(orders, shop.User(), 3)
	paid := shop.Order(orders, shop.User(), 2)
	if _, err := orders.Settle(ctx, paid.ID); err != nil {
		t.Fatal(err)
	}
	shop.Redis.ZAdd(ctx, queue.QueueKey(shop.Event.ID), redis.Z{Member: "u1"}, redis.Z{Member: "u2"})

	tokens := auth.NewTokenIssuer("0123456789abcdef0123456789abcdef")
	router, err := server.NewRouter(slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatal(err)
	}
	stats.NewHandler(stats.NewService(stats.NewRepo(shop.Pool), shop.Redis)).
		AdminRoutes(router.Group("/admin", auth.RequireUser(tokens), auth.RequireAdmin()))

	get := func(role, id string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/admin/events/"+id+"/stats", nil)
		if role != "" {
			token, err := tokens.Issue("00000000-0000-7000-8000-000000000001", role)
			if err != nil {
				t.Fatal(err)
			}
			req.AddCookie(&http.Cookie{Name: auth.AccessCookie, Value: token})
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	t.Run("admin sees live numbers", func(t *testing.T) {
		rec := get(auth.RoleAdmin, shop.Event.ID)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
		var body statsBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Categories) != 1 {
			t.Fatalf("categories = %+v", body.Categories)
		}
		c := body.Categories[0]
		if c.Name != "VIP" || c.Quota != 10 || c.Sold != 2 || c.Pending != 3 || c.Available == nil || *c.Available != 5 || c.Revenue != 200_000 {
			t.Fatalf("category = %+v (available %v)", c, c.Available)
		}
		if body.Totals.Sold != 2 || body.Totals.Pending != 3 || body.Totals.Available != 5 || body.Totals.Revenue != 200_000 {
			t.Fatalf("totals = %+v", body.Totals)
		}
		if body.Orders["PENDING"] != 1 || body.Orders["PAID"] != 1 || body.Orders["EXPIRED"] != 0 {
			t.Fatalf("orders = %v", body.Orders)
		}
		if body.Queue.Waiting != 2 || body.Queue.State != "OPEN" || body.Queue.HoldsActive != 1 {
			t.Fatalf("queue = %+v", body.Queue)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
		}
	})

	errorCases := []struct {
		name, role, id string
		want           int
	}{
		{"not logged in", "", shop.Event.ID, http.StatusUnauthorized},
		{"not admin", auth.RoleUser, shop.Event.ID, http.StatusForbidden},
		{"unknown event", auth.RoleAdmin, "01900000-0000-7000-8000-000000000000", http.StatusNotFound},
		{"invalid id", auth.RoleAdmin, "abc", http.StatusNotFound},
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			if rec := get(tt.role, tt.id); rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body.String())
			}
		})
	}
}
