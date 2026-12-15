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

func TestUpdateCategory(t *testing.T) {
	api := newTestAPI(t)
	e := api.createEvent()
	path := "/admin/categories/" + api.createCategory(e.ID, `{"name":"A","price":100,"quota":10}`).ID

	got := decode[adminCategoryResponse](t, api.admin(http.MethodPatch, path, `{"name":"B","price":200}`), http.StatusOK)
	if got.Name != "B" || got.Price != 200 || got.Quota != 10 {
		t.Fatalf("category = %+v", got)
	}

	api.exec(`UPDATE ticket_categories SET sold = 6`)
	wantError(t, api.admin(http.MethodPatch, path, `{"quota":5}`), http.StatusConflict, "quota_below_sold")
	if got := decode[adminCategoryResponse](t, api.admin(http.MethodPatch, path, `{"quota":6}`), http.StatusOK); got.Quota != 6 {
		t.Fatalf("quota = %d, want 6", got.Quota)
	}
	wantError(t, api.admin(http.MethodPatch, path, `{"quota":0}`), http.StatusBadRequest, "invalid_request")
	wantError(t, api.admin(http.MethodPatch, "/admin/categories/"+unknownID, `{}`), http.StatusNotFound, "category_not_found")

	api.exec(`UPDATE events SET status = 'PUBLISHED'`)
	wantError(t, api.admin(http.MethodPatch, path, `{"price":300}`), http.StatusConflict, "event_published")
}
