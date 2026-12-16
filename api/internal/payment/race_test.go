package payment_test

import (
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/testshop"
)

func TestSettlementRacesWithExpiry(t *testing.T) {
	captureLogs(t)
	const orders = 100
	s := newWebhookShop(t, orders)
	ids := make([]string, orders)
	for i := range ids {
		ids[i] = s.Order(s.orders, s.User(), 1).ID
	}
	s.recordTransitions()
	for _, id := range ids {
		if err := s.Redis.ZAdd(t.Context(), "holds:expiry", redis.Z{Score: float64(time.Now().Unix() - 1), Member: id}).Err(); err != nil {
			t.Fatal(err)
		}
	}

	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := s.orders.SweepHolds(t.Context()); err != nil {
			t.Error(err)
		}
	})
	for worker := range 4 {
		wg.Go(func() {
			for i := orders - 1 - worker; i >= 0; i -= 4 {
				s.mustNotify(notification(ids[i], "settlement"))
			}
		})
	}
	wg.Wait()
	for more := true; more; {
		var err error
		if more, err = s.orders.SweepHolds(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	history := map[string]int{}
	for _, id := range ids {
		history[testshop.Value[string](s.Shop, `SELECT string_agg(status, ' ' ORDER BY ctid) FROM transitions WHERE order_id = $1`, id)]++
	}
	paid, late := history["PAID"], history["EXPIRED PAID_LATE"]
	if paid+late != orders {
		t.Fatalf("histories = %v, want only PAID or EXPIRED PAID_LATE", history)
	}
	if paid == 0 || late == 0 {
		t.Logf("one side won every race: %v", history)
	}
	s.WantStock(orders - paid)
	s.wantHolds(0)
	if n := s.Redis.ZCard(t.Context(), "holds:expiry").Val(); n != 0 {
		t.Errorf("%d holds left to sweep", n)
	}
}
