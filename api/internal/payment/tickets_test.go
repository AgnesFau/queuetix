package payment_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/testshop"
)

func (s *shop) wantSold(want int) {
	s.T.Helper()
	sold := testshop.Value[int](s.Shop, `SELECT sold FROM ticket_categories WHERE id = $1`, s.Category.ID)
	tickets := testshop.Value[int](s.Shop, `SELECT count(*) FROM tickets WHERE category_id = $1`, s.Category.ID)
	if sold != want || tickets != want {
		s.T.Errorf("sold = %d with %d tickets, want %d", sold, tickets, want)
	}
}

func (s *shop) settle(orderID, amount string) map[string]string {
	n := notification(orderID, "settlement")
	n["gross_amount"] = amount
	return sign(n)
}

func TestSettlementIssuesTickets(t *testing.T) {
	s := newWebhookShop(t, 10)
	user := s.User()
	order := s.Order(s.orders, user, 3)
	n := s.settle(order.ID, "2700000.00")

	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { s.mustNotify(n) })
	}
	wg.Wait()

	s.wantSold(3)
	owned := testshop.Value[int](s.Shop, `SELECT count(*) FROM tickets WHERE order_id = $1 AND user_id = $2 AND status = 'VALID' AND code ~ '^QT-[A-Z2-7]{12}$'`, order.ID, user)
	if owned != 3 {
		t.Fatalf("%d valid tickets for the buyer, want 3", owned)
	}
}

func TestNoTicketsWithoutASettlementInTime(t *testing.T) {
	for _, status := range []string{"pending", "deny", "expire"} {
		s := newWebhookShop(t, 10)
		order := s.Order(s.orders, s.User(), 1)
		s.mustNotify(notification(order.ID, status))
		s.wantSold(0)
	}

	s := newWebhookShop(t, 10)
	order := s.Order(s.orders, s.User(), 1)
	s.mustNotify(notification(order.ID, "expire"))
	s.mustNotify(notification(order.ID, "settlement"))
	if got := s.Status(order.ID); got != "PAID_LATE" {
		t.Fatalf("status = %s", got)
	}
	s.wantSold(0)
}

func TestDatabaseRefusesToOversell(t *testing.T) {
	captureLogs(t)
	s := newWebhookShop(t, 2)
	first := s.Order(s.orders, s.User(), 2)
	s.mustNotify(s.settle(first.ID, "1800000.00"))
	s.Redis.Set(t.Context(), "stock:"+s.Event.ID+":"+s.Category.ID, 5, 0)
	second := s.Order(s.orders, s.User(), 1)

	wantError(t, s.notify(notification(second.ID, "settlement")), http.StatusServiceUnavailable, "unavailable")

	if got := s.Status(second.ID); got != "PENDING" {
		t.Fatalf("status = %s", got)
	}
	s.wantSold(2)
	s.wantPayments(2)
}

func TestManySettlementsAtOnce(t *testing.T) {
	const orders = 60
	s := newWebhookShop(t, orders)
	var wg sync.WaitGroup
	for range orders {
		id := s.Order(s.orders, s.User(), 1).ID
		wg.Go(func() { s.mustNotify(notification(id, "settlement")) })
	}
	wg.Wait()
	s.wantSold(orders)
	s.WantStock(0)
}

func TestPaidOrderQueuesOneEmail(t *testing.T) {
	s := newWebhookShop(t, 10)
	paid := s.Order(s.orders, s.User(), 1)
	failed := s.Order(s.orders, s.User(), 1)
	for range 3 {
		s.mustNotify(notification(paid.ID, "settlement"))
		s.mustNotify(notification(failed.ID, "expire"))
	}
	s.mustNotify(notification(failed.ID, "settlement"))

	if jobs := s.Redis.LRange(t.Context(), "jobs:ticket-emails", 0, -1).Val(); len(jobs) != 1 || jobs[0] != paid.ID {
		t.Fatalf("jobs = %v, want only %s", jobs, paid.ID)
	}
}
