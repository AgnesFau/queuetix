package event

import (
	"net/http"
	"testing"
)

func (a *testAPI) createCategory(eventID, body string) adminCategoryResponse {
	a.t.Helper()
	return decode[adminCategoryResponse](a.t, a.admin(http.MethodPost, "/admin/events/"+eventID+"/categories", body), http.StatusCreated)
}

func TestCreateCategory(t *testing.T) {
	api := newTestAPI(t)
	e := api.createEvent()

	got := api.createCategory(e.ID, `{"name":" Festival ","price":500000,"quota":100}`)
	if got.ID == "" || got.Name != "Festival" || got.Price != 500000 || got.Quota != 100 || got.Sold != 0 {
		t.Fatalf("category = %+v", got)
	}
	if free := api.createCategory(e.ID, `{"name":"Gratis","price":0,"quota":1}`); free.Price != 0 {
		t.Fatalf("free category = %+v", free)
	}

	path := "/admin/events/" + e.ID + "/categories"
	for _, body := range []string{
		`{}`,
		`{"name":"A","quota":1}`,
		`{"name":"","price":1,"quota":1}`,
		`{"name":"A","price":-1,"quota":1}`,
		`{"name":"A","price":1.5,"quota":1}`,
		`{"name":"A","price":1,"quota":0}`,
	} {
		wantError(t, api.admin(http.MethodPost, path, body), http.StatusBadRequest, "invalid_request")
	}
	valid := `{"name":"A","price":1,"quota":1}`
	wantError(t, api.admin(http.MethodPost, "/admin/events/"+unknownID+"/categories", valid), http.StatusNotFound, "event_not_found")

	api.exec(`UPDATE events SET status = 'PUBLISHED'`)
	wantError(t, api.admin(http.MethodPost, path, valid), http.StatusConflict, "event_published")
}
