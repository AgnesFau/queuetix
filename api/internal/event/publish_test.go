package event

import (
	"net/http"
	"testing"
)

func (a *testAPI) publishedEvent() adminEventResponse {
	a.t.Helper()
	e := a.createEvent()
	a.createCategory(e.ID, `{"name":"Festival","price":500000,"quota":100}`)
	a.createCategory(e.ID, `{"name":"VIP","price":900000,"quota":10}`)
	return decode[adminEventResponse](a.t, a.admin(http.MethodPost, "/admin/events/"+e.ID+"/publish", ""), http.StatusOK)
}

func TestPublishEvent(t *testing.T) {
	api := newTestAPI(t)
	empty := api.createEvent()
	wantError(t, api.admin(http.MethodPost, "/admin/events/"+empty.ID+"/publish", ""), http.StatusConflict, "event_has_no_categories")

	e := api.publishedEvent()
	if e.Status != StatusPublished {
		t.Fatalf("status = %q", e.Status)
	}
	wantError(t, api.admin(http.MethodPost, "/admin/events/"+e.ID+"/publish", ""), http.StatusConflict, "event_already_published")
	wantError(t, api.admin(http.MethodPost, "/admin/events/"+unknownID+"/publish", ""), http.StatusNotFound, "event_not_found")
}
