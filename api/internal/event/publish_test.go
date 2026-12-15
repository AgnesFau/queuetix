package event

import (
	"context"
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

func TestPublishLoadsStock(t *testing.T) {
	api := newTestAPI(t)
	e := api.createEvent()
	vip := api.createCategory(e.ID, `{"name":"VIP","price":1,"quota":10}`)
	festival := api.createCategory(e.ID, `{"name":"Festival","price":1,"quota":50}`)
	api.exec(`UPDATE ticket_categories SET sold = 3 WHERE id = $1`, vip.ID)
	if n := api.rdb.Exists(context.Background(), "stock:"+e.ID+":"+vip.ID).Val(); n != 0 {
		t.Fatal("stock loaded before publishing")
	}

	decode[adminEventResponse](t, api.admin(http.MethodPost, "/admin/events/"+e.ID+"/publish", ""), http.StatusOK)

	for id, want := range map[string]string{vip.ID: "7", festival.ID: "50"} {
		if got := api.rdb.Get(context.Background(), "stock:"+e.ID+":"+id).Val(); got != want {
			t.Errorf("stock = %q, want %q", got, want)
		}
	}
}

func TestPublishFailsWithoutRedis(t *testing.T) {
	api := newTestAPI(t)
	e := api.createEvent()
	api.createCategory(e.ID, `{"name":"VIP","price":1,"quota":10}`)
	_ = api.rdb.Close()

	wantError(t, api.admin(http.MethodPost, "/admin/events/"+e.ID+"/publish", ""), http.StatusInternalServerError, "internal_error")

	got := decode[adminList](t, api.admin(http.MethodGet, "/admin/events", ""), http.StatusOK).Events
	if got[0].Status != StatusDraft {
		t.Fatalf("status = %q, want DRAFT", got[0].Status)
	}
}
