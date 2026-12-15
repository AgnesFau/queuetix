package event

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

const unknownID = "00000000-0000-7000-8000-0000000000ff"

func TestUpdateDraftEvent(t *testing.T) {
	api := newTestAPI(t)
	e := api.createEvent()
	opens := e.SaleOpensAt.Add(time.Hour)
	body, _ := json.Marshal(map[string]any{"name": "Nama Baru", "sale_opens_at": opens})

	got := decode[adminEventResponse](t, api.admin(http.MethodPatch, "/admin/events/"+e.ID, string(body)), http.StatusOK)

	if got.Name != "Nama Baru" || !got.SaleOpensAt.Equal(opens) || got.Venue != e.Venue || got.Slug != e.Slug {
		t.Fatalf("event = %+v", got)
	}
}

func TestUpdatePublishedEvent(t *testing.T) {
	api := newTestAPI(t)
	e := api.createEvent()
	api.exec(`UPDATE events SET status = 'PUBLISHED'`)
	patch := func(fields map[string]any) (int, string) {
		body, _ := json.Marshal(fields)
		rec := api.admin(http.MethodPatch, "/admin/events/"+e.ID, string(body))
		return rec.Code, rec.Body.String()
	}

	safe := map[string]any{"name": "Baru", "venue": "Istora", "admission_rate": 50, "starts_at": e.StartsAt, "sale_opens_at": e.SaleOpensAt, "sale_closes_at": e.SaleClosesAt}
	if code, body := patch(safe); code != http.StatusOK {
		t.Fatalf("safe fields: %d %s", code, body)
	}
	for _, field := range []string{"starts_at", "sale_opens_at", "sale_closes_at"} {
		rec := api.admin(http.MethodPatch, "/admin/events/"+e.ID, `{"`+field+`":"2030-01-01T00:00:00Z"}`)
		wantError(t, rec, http.StatusConflict, "event_published")
	}
}

func TestUpdateEventRejected(t *testing.T) {
	api := newTestAPI(t)
	e := api.createEvent()
	wantError(t, api.admin(http.MethodPatch, "/admin/events/"+unknownID, `{}`), http.StatusNotFound, "event_not_found")
	wantError(t, api.admin(http.MethodPatch, "/admin/events/nope", `{}`), http.StatusNotFound, "event_not_found")
	wantError(t, api.admin(http.MethodPatch, "/admin/events/"+e.ID, `{"name":""}`), http.StatusBadRequest, "invalid_request")
	wantError(t, api.admin(http.MethodPatch, "/admin/events/"+e.ID, `{"sale_closes_at":"2000-01-01T00:00:00Z"}`), http.StatusBadRequest, "invalid_request")
}
