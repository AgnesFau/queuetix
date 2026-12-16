package payment_test

import (
	"net/http"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/testshop"
)

func (s *shop) wantHolds(want int) {
	s.T.Helper()
	got, err := s.Redis.Get(s.T.Context(), "holds_active:"+s.Event.ID).Int()
	if err != nil || got != want {
		s.T.Errorf("active holds = %d (%v), want %d", got, err, want)
	}
}

func TestWebhookTransitions(t *testing.T) {
	tests := []struct {
		name       string
		status     string
		statusCode string
		fraud      string
		want       string
		wantStock  int
		wantHolds  int
	}{
		{"settlement", "settlement", "200", "", "PAID", 9, 0},
		{"settlement accepted", "settlement", "200", "accept", "PAID", 9, 0},
		{"capture accepted", "capture", "200", "accept", "PAID", 9, 0},
		{"capture challenged", "capture", "201", "challenge", "PENDING", 9, 1},
		{"capture refused as fraud", "capture", "200", "deny", "PENDING", 9, 1},
		{"settlement signed as pending", "settlement", "201", "", "PENDING", 9, 1},
		{"pending", "pending", "201", "", "PENDING", 9, 1},
		{"deny can be retried", "deny", "202", "deny", "PENDING", 9, 1},
		{"cancel", "cancel", "200", "", "FAILED", 10, 0},
		{"expire", "expire", "202", "", "FAILED", 10, 0},
		{"unknown status", "refund", "200", "", "PENDING", 9, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newWebhookShop(t, 10)
			order := s.Order(s.orders, s.User(), 1)
			n := notification(order.ID, tt.status)
			n["status_code"], n["fraud_status"] = tt.statusCode, tt.fraud

			s.mustNotify(sign(n))

			if got := s.Status(order.ID); got != tt.want {
				t.Errorf("status = %s, want %s", got, tt.want)
			}
			paid := testshop.Value[bool](s.Shop, `SELECT paid_at IS NOT NULL FROM orders`)
			if paid != (tt.want == "PAID") {
				t.Errorf("paid_at set = %t", paid)
			}
			s.WantStock(tt.wantStock)
			s.wantHolds(tt.wantHolds)
			s.wantPayments(1)
		})
	}
}

func TestPaymentSucceedsAfterADeniedAttempt(t *testing.T) {
	s := newWebhookShop(t, 10)
	order := s.Order(s.orders, s.User(), 1)
	denied := notification(order.ID, "deny")
	denied["transaction_id"] = "first-card"

	s.mustNotify(denied)
	s.mustNotify(notification(order.ID, "settlement"))

	if got := s.Status(order.ID); got != "PAID" {
		t.Fatalf("status = %s", got)
	}
	s.WantStock(9)
}

func TestPaidOrderNeverFails(t *testing.T) {
	s := newWebhookShop(t, 10)
	order := s.Order(s.orders, s.User(), 1)
	for _, status := range []string{"settlement", "pending", "deny", "expire", "cancel"} {
		s.mustNotify(notification(order.ID, status))
	}
	if got := s.Status(order.ID); got != "PAID" {
		t.Fatalf("status = %s", got)
	}
	s.WantStock(9)
	s.wantHolds(0)
}

func TestRepeatedWebhookFinishesTheHold(t *testing.T) {
	s := newWebhookShop(t, 10)
	order := s.Order(s.orders, s.User(), 1)
	s.mustNotify(notification(order.ID, "pending"))
	s.Exec(`UPDATE orders SET status = 'PAID'`)
	s.wantHolds(1)

	s.mustNotify(notification(order.ID, "settlement"))
	s.wantHolds(0)
	s.WantStock(9)
}

func TestPayFreeOrder(t *testing.T) {
	provider := &fakeProvider{}
	s := newShop(t, provider, 0, 10)
	user := s.User()
	order := s.Order(s.orders, user, 2)

	if c := decodeCheckout(t, s.pay(user, order.ID)); !c.Paid || c.Token != "" {
		t.Fatalf("checkout = %+v", c)
	}
	if got := s.Status(order.ID); got != "PAID" || len(provider.sent) != 0 {
		t.Fatalf("status = %s, %d transactions", got, len(provider.sent))
	}
	s.WantStock(8)
	s.wantHolds(0)
	wantError(t, s.pay(user, order.ID), http.StatusConflict, "order_not_payable")
}
