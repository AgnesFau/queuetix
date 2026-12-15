package booking_test

import (
	"net/http"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

type detail struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	TotalAmount int64  `json:"total_amount"`
	Event       struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"event"`
	Items []struct {
		CategoryName string `json:"category_name"`
		Quantity     int    `json:"quantity"`
		UnitPrice    int64  `json:"unit_price"`
	} `json:"items"`
}

func TestGetOrder(t *testing.T) {
	s := newShop(t, 10, 10)
	users := s.newUsers(2)
	created := decode[order](t, s.buy(users[0], 1, 2), http.StatusCreated)
	s.exec(`UPDATE ticket_categories SET price = price + 1`)
	path := "/orders/" + created.ID

	got := decode[detail](t, s.do(users[0], http.MethodGet, path, "", ""), http.StatusOK)

	if got.ID != created.ID || got.Status != "PENDING" || got.TotalAmount != created.TotalAmount || got.Event.Slug != s.event.Slug {
		t.Fatalf("order = %+v", got)
	}
	if len(got.Items) != 2 || got.Items[0].CategoryName != "VIP" || got.Items[1].Quantity != 2 || got.Items[1].UnitPrice != 400_000 {
		t.Fatalf("items = %+v", got.Items)
	}

	wantError(t, s.do(users[1], http.MethodGet, path, "", ""), http.StatusNotFound, "order_not_found")
	wantError(t, s.do(users[0], http.MethodGet, "/orders/"+uuid.NewV7(), "", ""), http.StatusNotFound, "order_not_found")
	wantError(t, s.do(users[0], http.MethodGet, "/orders/nope", "", ""), http.StatusNotFound, "order_not_found")
	wantError(t, s.do("", http.MethodGet, path, "", ""), http.StatusUnauthorized, "unauthorized")
}

func TestListMyOrders(t *testing.T) {
	s := newShop(t, 10, 10)
	users := s.newUsers(2)
	first := decode[order](t, s.buy(users[0], 1, 1), http.StatusCreated)
	s.event, s.vip, s.fest = s.newEvent(5, 5)
	second := decode[order](t, s.buy(users[0], 0, 2), http.StatusCreated)

	type list struct {
		Orders []detail `json:"orders"`
	}
	got := decode[list](t, s.do(users[0], http.MethodGet, "/me/orders", "", ""), http.StatusOK).Orders
	if len(got) != 2 || got[0].ID != second.ID || got[1].ID != first.ID || len(got[0].Items) != 1 || len(got[1].Items) != 2 {
		t.Fatalf("orders = %+v", got)
	}
	if rec := s.do(users[1], http.MethodGet, "/me/orders", "", ""); rec.Body.String() != `{"orders":[]}` {
		t.Fatalf("other user: %d %s", rec.Code, rec.Body)
	}
	wantError(t, s.do("", http.MethodGet, "/me/orders", "", ""), http.StatusUnauthorized, "unauthorized")
}
