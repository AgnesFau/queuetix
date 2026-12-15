package event

import (
	"net/http"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/auth"
)

type adminList struct {
	Events []adminEventWithCategories `json:"events"`
}

func TestAdminListEvents(t *testing.T) {
	api := newTestAPI(t)
	if got := decode[adminList](t, api.admin(http.MethodGet, "/admin/events", ""), http.StatusOK); got.Events == nil || len(got.Events) != 0 {
		t.Fatalf("empty list = %+v", got)
	}
	draft, published := api.createEvent(), api.createEvent()
	api.exec(`UPDATE events SET status = 'PUBLISHED' WHERE id = $1`, published.ID)
	api.exec(`INSERT INTO ticket_categories (event_id, name, price, quota, sold) VALUES ($1, 'Festival', 500000, 10, 3), ($1, 'VIP', 900000, 5, 0)`, published.ID)

	got := decode[adminList](t, api.admin(http.MethodGet, "/admin/events", ""), http.StatusOK).Events

	if len(got) != 2 || got[0].ID != published.ID || got[0].Status != StatusPublished || got[1].ID != draft.ID || got[1].Status != StatusDraft {
		t.Fatalf("events = %+v", got)
	}
	if c := got[0].Categories; len(c) != 2 || c[0].Name != "VIP" || c[1].Sold != 3 {
		t.Fatalf("categories = %+v", c)
	}
	if got[1].Categories == nil {
		t.Fatal("categories of an empty event must be [], not null")
	}
	wantError(t, api.as(auth.RoleUser, http.MethodGet, "/admin/events", ""), http.StatusForbidden, "forbidden")
}
