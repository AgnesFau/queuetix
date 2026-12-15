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
