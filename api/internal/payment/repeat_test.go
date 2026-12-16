package payment_test

import (
	"sync"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/testshop"
)

func (s *shop) recordTransitions() {
	s.T.Helper()
	s.Exec(`CREATE TABLE transitions (order_id UUID, status TEXT)`)
	s.Exec(`CREATE FUNCTION record_transition() RETURNS trigger LANGUAGE plpgsql AS
		'BEGIN INSERT INTO transitions VALUES (NEW.id, NEW.status); RETURN NEW; END'`)
	s.Exec(`CREATE TRIGGER transitions AFTER UPDATE ON orders FOR EACH ROW EXECUTE FUNCTION record_transition()`)
}

func (s *shop) wantTransitions(want string) {
	s.T.Helper()
	if got := testshop.Value[string](s.Shop, `SELECT coalesce(string_agg(status, ' '), '') FROM transitions`); got != want {
		s.T.Errorf("transitions = %q, want %q", got, want)
	}
}

func TestWebhookSentThreeTimes(t *testing.T) {
	tests := []struct {
		status    string
		want      string
		wantStock int
	}{
		{"settlement", "PAID", 9},
		{"expire", "FAILED", 10},
	}
	for _, tt := range tests {
		send := map[string]func(s *shop, n map[string]string){
			"in a row": func(s *shop, n map[string]string) {
				for range 3 {
					s.mustNotify(n)
				}
			},
			"at once": func(s *shop, n map[string]string) {
				var wg sync.WaitGroup
				for range 3 {
					wg.Go(func() { s.mustNotify(n) })
				}
				wg.Wait()
			},
		}
		for name, deliver := range send {
			t.Run(tt.status+" "+name, func(t *testing.T) {
				s := newWebhookShop(t, 10)
				order := s.Order(s.orders, s.User(), 1)
				s.recordTransitions()

				deliver(s, notification(order.ID, tt.status))

				s.wantTransitions(tt.want)
				s.wantPayments(1)
				s.WantStock(tt.wantStock)
				s.wantHolds(0)
			})
		}
	}
}
