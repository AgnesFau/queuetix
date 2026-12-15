package booking_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func inParallel(n int, call func(i int) *httptest.ResponseRecorder) []*httptest.ResponseRecorder {
	results := make([]*httptest.ResponseRecorder, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			results[i] = call(i)
		})
	}
	close(start)
	wg.Wait()
	return results
}

func (s *shop) wantOutcomes(results []*httptest.ResponseRecorder, wantCreated int, rejections ...string) {
	s.t.Helper()
	created := 0
	for _, rec := range results {
		if rec.Code == http.StatusCreated {
			created++
			continue
		}
		expected := false
		for _, code := range rejections {
			expected = expected || rec.Code == http.StatusConflict && strings.Contains(rec.Body.String(), `"`+code+`"`)
		}
		if !expected {
			s.t.Errorf("unexpected response: %d %s", rec.Code, rec.Body)
		}
	}
	if created != wantCreated {
		s.t.Errorf("%d requests succeeded, want %d", created, wantCreated)
	}
}

func TestThousandBuyersNeverOversell(t *testing.T) {
	const buyers, stock = 1000, 100
	s := newShop(t, stock, 1)
	users := s.newUsers(buyers)

	results := inParallel(buyers, func(i int) *httptest.ResponseRecorder { return s.buy(users[i], 1, 0) })

	s.wantOutcomes(results, stock, "sold_out")
	s.wantStock(0, 1)
	if n := s.count(`SELECT coalesce(sum(quantity), 0) FROM order_items WHERE category_id = $1`, s.vip.ID); n != stock {
		t.Fatalf("%d tickets in orders, want %d", n, stock)
	}
}

func TestMixedQuantitiesNeverOversell(t *testing.T) {
	const buyers, stock = 300, 101
	s := newShop(t, stock, 1)
	users := s.newUsers(buyers)

	inParallel(buyers, func(i int) *httptest.ResponseRecorder { return s.buy(users[i], i%4+1, 0) })

	s.wantStock(0, 1)
	if n := s.count(`SELECT coalesce(sum(quantity), 0) FROM order_items WHERE category_id = $1`, s.vip.ID); n != stock {
		t.Fatalf("%d tickets in orders, want %d", n, stock)
	}
}

func TestOneUserInParallelGetsOnePendingOrder(t *testing.T) {
	s := newShop(t, 1000, 1000)
	user := s.newUsers(1)[0]

	results := inParallel(100, func(int) *httptest.ResponseRecorder { return s.buy(user, 1, 1) })

	s.wantOutcomes(results, 1, "order_pending")
	s.wantStock(999, 999)
	if n := s.count(`SELECT count(*) FROM orders WHERE status = 'PENDING'`); n != 1 {
		t.Fatalf("%d pending orders, want 1", n)
	}
}

func TestOneUserNeverExceedsTheTicketLimit(t *testing.T) {
	s := newShop(t, 1000, 1)
	user := s.newUsers(1)[0]
	for range 3 {
		inParallel(30, func(int) *httptest.ResponseRecorder { return s.buy(user, 3, 0) })
		s.exec(`UPDATE orders SET status = 'PAID'`)
		s.rdb.Del(t.Context(), "pending:"+s.event.ID+":"+user)
	}

	if n := s.count(`SELECT sum(quantity) FROM order_items`); n != 3 {
		t.Fatalf("user owns %d tickets, want 3", n)
	}
	wantError(t, s.buy(user, 2, 0), http.StatusConflict, "ticket_limit")
	decode[order](t, s.buy(user, 1, 0), http.StatusCreated)
	s.wantStock(996, 1)
}

func TestDoubleClickCreatesOneOrder(t *testing.T) {
	s := newShop(t, 10, 10)
	user := s.newUsers(1)[0]
	send := func(int) *httptest.ResponseRecorder {
		return s.do(user, http.MethodPost, "/orders", "click-1", s.body(1, 1))
	}

	results := inParallel(50, send)
	results = append(results, send(0))

	ids := make(map[string]bool)
	for _, rec := range results {
		if rec.Code == http.StatusCreated {
			ids[decode[order](t, rec, http.StatusCreated).ID] = true
		} else {
			wantError(t, rec, http.StatusConflict, "request_in_progress")
		}
	}
	if len(ids) != 1 {
		t.Fatalf("responses mention %d orders, want 1", len(ids))
	}
	if n := s.count(`SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("%d orders stored, want 1", n)
	}
	s.wantStock(9, 9)
}

func TestDoubleClickWithoutTheRedisLock(t *testing.T) {
	s := newShop(t, 10, 10)
	user := s.newUsers(1)[0]
	results := inParallel(50, func(int) *httptest.ResponseRecorder {
		s.rdb.Del(t.Context(), "idem:"+user+":click-1")
		return s.do(user, http.MethodPost, "/orders", "click-1", s.body(1, 1))
	})
	for _, rec := range results {
		if rec.Code != http.StatusCreated && rec.Code != http.StatusConflict {
			t.Errorf("unexpected response: %d %s", rec.Code, rec.Body)
		}
	}
	if n := s.count(`SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("%d orders stored, want 1", n)
	}
	s.wantStock(9, 9)
}
