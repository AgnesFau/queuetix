package payment_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/testshop"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}

func TestLatePayment(t *testing.T) {
	for _, status := range []string{"EXPIRED", "FAILED", "CANCELLED"} {
		t.Run(status, func(t *testing.T) {
			logs := captureLogs(t)
			s := newWebhookShop(t, 10)
			order := s.Order(s.orders, s.User(), 1)
			s.Exec(`UPDATE orders SET status = $1`, status)

			for range 3 {
				s.mustNotify(notification(order.ID, "settlement"))
			}
			s.mustNotify(notification(order.ID, "expire"))

			if got := s.Status(order.ID); got != "PAID_LATE" {
				t.Fatalf("status = %s", got)
			}
			if !testshop.Value[bool](s.Shop, `SELECT paid_at IS NOT NULL FROM orders`) {
				t.Error("paid_at is not set")
			}
			s.WantStock(10)
			s.wantHolds(0)
			if n := strings.Count(logs.String(), `"level":"WARN"`); n != 1 || !strings.Contains(logs.String(), order.ID) {
				t.Errorf("%d warnings, want 1: %s", n, logs)
			}
		})
	}
}
