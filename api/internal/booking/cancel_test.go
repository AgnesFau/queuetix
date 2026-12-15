package booking_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

func TestCancelOrder(t *testing.T) {
	s := newShop(t, 10, 10)
	users := s.newUsers(2)
	created := decode[order](t, s.buy(users[0], 1, 3), http.StatusCreated)
	path := "/orders/" + created.ID + "/cancel"

	wantError(t, s.do(users[1], http.MethodPost, path, "", ""), http.StatusNotFound, "order_not_found")
	wantError(t, s.do("", http.MethodPost, path, "", ""), http.StatusUnauthorized, "unauthorized")
	wantError(t, s.do(users[0], http.MethodPost, "/orders/"+uuid.NewV7()+"/cancel", "", ""), http.StatusNotFound, "order_not_found")
	s.wantStock(9, 7)

	for _, p := range []string{path, path, "/orders/" + strings.ToUpper(created.ID) + "/cancel"} {
		got := decode[detail](t, s.do(users[0], http.MethodPost, p, "", ""), http.StatusOK)
		if got.Status != "CANCELLED" {
			t.Fatalf("status = %q", got.Status)
		}
		s.wantStock(10, 10)
	}
	decode[order](t, s.buy(users[0], 1, 3), http.StatusCreated)
}

func TestCancelPaidOrder(t *testing.T) {
	s := newShop(t, 10, 10)
	user := s.newUsers(1)[0]
	created := decode[order](t, s.buy(user, 1, 0), http.StatusCreated)
	s.exec(`UPDATE orders SET status = 'PAID'`)
	wantError(t, s.do(user, http.MethodPost, "/orders/"+created.ID+"/cancel", "", ""), http.StatusConflict, "order_not_pending")
	s.wantStock(9, 10)
}

func TestCancelInParallelReturnsStockOnce(t *testing.T) {
	s := newShop(t, 10, 10)
	user := s.newUsers(1)[0]
	created := decode[order](t, s.buy(user, 2, 2), http.StatusCreated)
	var wg sync.WaitGroup
	for range 30 {
		wg.Go(func() {
			if rec := s.do(user, http.MethodPost, "/orders/"+created.ID+"/cancel", "", ""); rec.Code != http.StatusOK {
				t.Errorf("cancel: %d %s", rec.Code, rec.Body)
			}
		})
	}
	wg.Wait()
	s.wantStock(10, 10)
}
