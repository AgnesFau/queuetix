package payment_test

import (
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

func TestPay(t *testing.T) {
	provider := &fakeProvider{}
	s := newShop(t, provider, 900_000, 10)
	user := s.User()
	order := s.Order(s.orders, user, 2)

	wantError(t, s.pay("", order.ID), http.StatusUnauthorized, "unauthorized")
	wantError(t, s.pay(s.User(), order.ID), http.StatusNotFound, "order_not_found")
	wantError(t, s.pay(user, uuid.NewV7()), http.StatusNotFound, "order_not_found")
	wantError(t, s.pay(user, "x"), http.StatusNotFound, "order_not_found")

	first := decodeCheckout(t, s.pay(user, order.ID))
	if second := decodeCheckout(t, s.pay(user, order.ID)); second != first {
		t.Fatalf("second checkout = %+v, want the first %+v", second, first)
	}
	if len(provider.sent) != 1 {
		t.Fatalf("%d transactions created, want 1", len(provider.sent))
	}
	sent := provider.sent[0]
	if sent.OrderID != order.ID || sent.Amount != 1_800_000 || sent.FinishURL != "https://shop.test/orders/"+order.ID+"/result" {
		t.Fatalf("sent %+v", sent)
	}
	if end := sent.StartsAt.Add(sent.Duration); !end.Equal(order.ExpiresAt.Add(-time.Minute)) {
		t.Fatalf("payment closes at %s, want one minute before %s", end, order.ExpiresAt)
	}
}

func TestPayNeedsAPendingOrder(t *testing.T) {
	s := newShop(t, &fakeProvider{}, 900_000, 10)
	user := s.User()
	order := s.Order(s.orders, user, 1)

	s.Exec(`UPDATE orders SET expires_at = now() + interval '59 seconds'`)
	wantError(t, s.pay(user, order.ID), http.StatusConflict, "order_expired")
	for _, status := range []string{"PAID", "EXPIRED", "FAILED", "CANCELLED", "PAID_LATE"} {
		s.Exec(`UPDATE orders SET status = $1`, status)
		wantError(t, s.pay(user, order.ID), http.StatusConflict, "order_not_payable")
	}
}

func TestPayWhenTheProviderFails(t *testing.T) {
	provider := &fakeProvider{err: errors.New("down")}
	s := newShop(t, provider, 900_000, 10)
	user := s.User()
	order := s.Order(s.orders, user, 1)

	wantError(t, s.pay(user, order.ID), http.StatusServiceUnavailable, "payment_unavailable")
	provider.err = nil
	decodeCheckout(t, s.pay(user, order.ID))
}

func TestPayWithoutProvider(t *testing.T) {
	s := newShop(t, nil, 900_000, 10)
	user := s.User()
	wantError(t, s.pay(user, s.Order(s.orders, user, 1).ID), http.StatusServiceUnavailable, "payment_unavailable")
}

func TestPayInParallelCreatesOneTransaction(t *testing.T) {
	provider := &fakeProvider{}
	s := newShop(t, provider, 900_000, 10)
	user := s.User()
	order := s.Order(s.orders, user, 1)
	var wg sync.WaitGroup
	for range 30 {
		wg.Go(func() {
			if rec := s.pay(user, order.ID); rec.Code != http.StatusOK && rec.Code != http.StatusConflict {
				t.Errorf("pay: %d %s", rec.Code, rec.Body)
			}
		})
	}
	wg.Wait()
	decodeCheckout(t, s.pay(user, order.ID))
	if len(provider.sent) != 1 {
		t.Fatalf("%d transactions created, want 1", len(provider.sent))
	}
}
