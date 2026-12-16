package booking_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/jobqueue"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

const expiryKey = "holds:expiry"

func (s *shop) sweeper() *booking.Service {
	return booking.NewService(booking.NewRepo(s.pool), booking.NewStock(s.rdb), ticket.Issuer{}, jobqueue.New(s.rdb, jobqueue.TicketEmails))
}

func (s *shop) sweep() {
	s.t.Helper()
	for more := true; more; {
		var err error
		if more, err = s.sweeper().SweepHolds(s.t.Context()); err != nil {
			s.t.Fatal(err)
		}
	}
}

func (s *shop) expireHolds() {
	s.t.Helper()
	ctx := s.t.Context()
	ids, err := s.rdb.ZRange(ctx, expiryKey, 0, -1).Result()
	if err != nil {
		s.t.Fatal(err)
	}
	for _, id := range ids {
		if err := s.rdb.ZAdd(ctx, expiryKey, redis.Z{Score: float64(time.Now().Unix() - 1), Member: id}).Err(); err != nil {
			s.t.Fatal(err)
		}
	}
}

func (s *shop) wantNoHolds() {
	s.t.Helper()
	ctx := s.t.Context()
	if n := s.rdb.ZCard(ctx, expiryKey).Val(); n != 0 {
		s.t.Errorf("%d holds left to sweep", n)
	}
	if n := s.rdb.Get(ctx, "holds_active:"+s.event.ID).Val(); n != "0" {
		s.t.Errorf("active holds = %q, want 0", n)
	}
	if n := len(s.rdb.Keys(ctx, "hold:*").Val()); n != 0 {
		s.t.Errorf("%d hold records left", n)
	}
}

func TestSweepExpiresUnpaidOrders(t *testing.T) {
	s := newShop(t, 10, 10)
	users := s.newUsers(2)
	created := decode[order](t, s.buy(users[0], 1, 3), http.StatusCreated)

	s.sweep()
	s.wantStock(9, 7)

	s.expireHolds()
	decode[order](t, s.buy(users[1], 1, 0), http.StatusCreated)
	s.sweep()
	s.wantStock(9, 10)
	got := decode[detail](t, s.do(users[0], http.MethodGet, "/orders/"+created.ID, "", ""), http.StatusOK)
	if got.Status != "EXPIRED" {
		t.Fatalf("status = %s", got.Status)
	}
	decode[order](t, s.buy(users[0], 4, 0), http.StatusCreated)
}

func TestSweepByOrderStatus(t *testing.T) {
	tests := []struct {
		status    string
		want      string
		wantStock int
	}{
		{"PENDING", "EXPIRED", 10},
		{"PAID", "PAID", 8},
		{"CANCELLED", "CANCELLED", 10},
		{"FAILED", "FAILED", 10},
		{"EXPIRED", "EXPIRED", 10},
		{"PAID_LATE", "PAID_LATE", 10},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			s := newShop(t, 10, 10)
			decode[order](t, s.buy(s.newUsers(1)[0], 2, 0), http.StatusCreated)
			s.exec(`UPDATE orders SET status = $1`, tt.status)
			s.expireHolds()

			s.sweep()
			s.sweep()

			if n := s.count(`SELECT count(*) FROM orders WHERE status = $1`, tt.want); n != 1 {
				t.Errorf("order is not %s", tt.want)
			}
			s.wantStock(tt.wantStock, 10)
			s.wantNoHolds()
		})
	}
}

func TestSweepReleasesHoldsWithoutAnOrder(t *testing.T) {
	s := newShop(t, 10, 10)
	user := s.newUsers(1)[0]
	err := booking.NewStock(s.rdb).Hold(t.Context(), booking.Hold{
		OrderID: uuid.NewV7(), EventID: s.event.ID, UserID: user,
		Items: map[string]int{s.vip.ID: 4}, ExpiresAt: time.Now().Add(-time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	s.wantStock(6, 10)

	s.sweep()
	s.wantStock(10, 10)
	s.wantNoHolds()
	decode[order](t, s.buy(user, 4, 0), http.StatusCreated)
}

func TestSweepIgnoresUnknownMembers(t *testing.T) {
	s := newShop(t, 10, 10)
	s.rdb.ZAdd(t.Context(), expiryKey, redis.Z{Score: 1, Member: "not-an-order"})
	s.sweep()
	if n := s.rdb.ZCard(t.Context(), expiryKey).Val(); n != 0 {
		t.Fatalf("%d members left", n)
	}
}

func TestSweepManyHoldsInParallel(t *testing.T) {
	const orders = 250
	s := newShop(t, orders, 1)
	for _, user := range s.newUsers(orders) {
		decode[order](t, s.buy(user, 1, 0), http.StatusCreated)
	}
	s.wantStock(0, 1)
	s.expireHolds()

	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			for more := true; more; {
				var err error
				if more, err = s.sweeper().SweepHolds(context.Background()); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	s.sweep()
	if n := s.count(`SELECT count(*) FROM orders WHERE status = 'EXPIRED'`); n != orders {
		t.Fatalf("%d orders expired, want %d", n, orders)
	}
	s.wantStock(orders, 1)
	s.wantNoHolds()
}
