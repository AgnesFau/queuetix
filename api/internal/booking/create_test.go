package booking_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

func TestCreateOrder(t *testing.T) {
	s := newShop(t, 10, 20)
	user := s.newUsers(1)[0]
	before := time.Now()

	got := decode[order](t, s.buy(user, 1, 3), http.StatusCreated)

	if got.Status != "PENDING" || got.EventID != s.event.ID || got.TotalAmount != 900_000+3*400_000 || len(got.Items) != 2 {
		t.Fatalf("order = %+v", got)
	}
	if left := got.ExpiresAt.Sub(before); left < 10*time.Minute-2*time.Second || left > 10*time.Minute+2*time.Second {
		t.Fatalf("expires in %s, want 10 minutes", left)
	}
	s.wantStock(9, 17)
	if n := s.count(`SELECT sum(quantity) FROM order_items WHERE order_id = $1`, got.ID); n != 4 {
		t.Fatalf("stored quantity = %d", n)
	}
	if n := s.rdb.Exists(context.Background(), "hold:"+got.ID).Val(); n != 1 {
		t.Fatal("order id does not match the hold")
	}
}

func TestCreateOrderRejected(t *testing.T) {
	s := newShop(t, 1, 20)
	user := s.newUsers(1)[0]
	_, otherVIP, _ := s.newEvent(5, 5)
	items := func(list string) string { return fmt.Sprintf(`{"event_id":%q,"items":[%s]}`, s.event.ID, list) }
	item := func(id string, n int) string { return fmt.Sprintf(`{"category_id":%q,"quantity":%d}`, id, n) }

	tests := []struct {
		name, body string
		status     int
		code       string
	}{
		{"no items", items(""), http.StatusBadRequest, "invalid_request"},
		{"zero quantity", items(item(s.vip.ID, 0)), http.StatusBadRequest, "invalid_request"},
		{"negative quantity", items(item(s.vip.ID, -1) + "," + item(s.fest.ID, 2)), http.StatusBadRequest, "invalid_request"},
		{"same category twice", items(item(s.fest.ID, 1) + "," + item(s.fest.ID, 1)), http.StatusBadRequest, "invalid_request"},
		{"five tickets", items(item(s.vip.ID, 1) + "," + item(s.fest.ID, 4)), http.StatusConflict, "ticket_limit"},
		{"huge quantity", items(item(s.fest.ID, 1<<40)), http.StatusConflict, "ticket_limit"},
		{"sold out", items(item(s.vip.ID, 2)), http.StatusConflict, "sold_out"},
		{"category of another event", items(item(otherVIP.ID, 1)), http.StatusNotFound, "category_not_found"},
		{"malformed category", items(item("nope", 1)), http.StatusNotFound, "category_not_found"},
		{"unknown event", `{"event_id":"` + uuid.NewV7() + `","items":[]}`, http.StatusNotFound, "event_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantError(t, s.do(user, http.MethodPost, "/orders", uuid.NewV7(), tt.body), tt.status, tt.code)
		})
	}

	wantError(t, s.do("", http.MethodPost, "/orders", "k", s.body(1, 0)), http.StatusUnauthorized, "unauthorized")
	wantError(t, s.do(user, http.MethodPost, "/orders", "", s.body(1, 0)), http.StatusBadRequest, "invalid_request")
	s.exec(`UPDATE events SET sale_opens_at = now() + interval '1 minute' WHERE id = $1`, s.event.ID)
	wantError(t, s.buy(user, 1, 0), http.StatusForbidden, "sale_not_open")

	s.wantStock(1, 20)
	if n := s.count(`SELECT count(*) FROM orders`); n != 0 {
		t.Fatalf("%d orders created", n)
	}
}

func TestSecondPendingOrderIsRejected(t *testing.T) {
	s := newShop(t, 10, 10)
	user := s.newUsers(1)[0]
	decode[order](t, s.buy(user, 1, 0), http.StatusCreated)
	wantError(t, s.buy(user, 1, 0), http.StatusConflict, "order_pending")
	s.wantStock(9, 10)
}

func TestFailedInsertReleasesStock(t *testing.T) {
	t.Run("database error", func(t *testing.T) {
		s := newShop(t, 10, 10)
		wantError(t, s.buy(uuid.NewV7(), 2, 2), http.StatusInternalServerError, "internal_error")
		s.wantStock(10, 10)
	})
	t.Run("pending order unknown to redis", func(t *testing.T) {
		s := newShop(t, 10, 10)
		user := s.newUsers(1)[0]
		decode[order](t, s.buy(user, 1, 0), http.StatusCreated)
		s.rdb.Del(context.Background(), "pending:"+s.event.ID+":"+user)
		wantError(t, s.buy(user, 1, 0), http.StatusConflict, "order_pending")
		s.wantStock(9, 10)
	})
}

func TestRetryAfterTheStoredResponseIsLost(t *testing.T) {
	s := newShop(t, 10, 10)
	user := s.newUsers(1)[0]
	key := uuid.NewV7()
	first := decode[order](t, s.do(user, http.MethodPost, "/orders", key, s.body(1, 1)), http.StatusCreated)
	s.rdb.Del(context.Background(), "idem:"+user+":"+key)

	second := decode[order](t, s.do(user, http.MethodPost, "/orders", key, s.body(1, 1)), http.StatusCreated)

	if second.ID != first.ID || len(second.Items) != 2 {
		t.Fatalf("second = %+v, want order %s", second, first.ID)
	}
	s.wantStock(9, 9)
}
