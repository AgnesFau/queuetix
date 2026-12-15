package event

import (
	"net/http"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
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

func TestDeleteCategory(t *testing.T) {
	api := newTestAPI(t)
	e := api.createEvent()
	first := "/admin/categories/" + api.createCategory(e.ID, `{"name":"A","price":1,"quota":1}`).ID
	second := "/admin/categories/" + api.createCategory(e.ID, `{"name":"B","price":1,"quota":1}`).ID

	if rec := api.admin(http.MethodDelete, first, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	wantError(t, api.admin(http.MethodDelete, first, ""), http.StatusNotFound, "category_not_found")

	api.exec(`CREATE TABLE uses_category (category_id UUID REFERENCES ticket_categories (id))`)
	api.exec(`INSERT INTO uses_category SELECT id FROM ticket_categories`)
	wantError(t, api.admin(http.MethodDelete, second, ""), http.StatusConflict, "category_has_orders")
	api.exec(`DROP TABLE uses_category`)
	api.exec(`UPDATE events SET status = 'PUBLISHED'`)
	wantError(t, api.admin(http.MethodDelete, second, ""), http.StatusConflict, "last_category")
}

func TestUpdateQuotaOfPublishedEventAdjustsStock(t *testing.T) {
	api := newTestAPI(t)
	e := api.createEvent()
	c := api.createCategory(e.ID, `{"name":"A","price":1,"quota":10}`)
	path, key := "/admin/categories/"+c.ID, "stock:"+e.ID+":"+c.ID
	stock := func(want string) {
		t.Helper()
		if got := api.rdb.Get(t.Context(), key).Val(); got != want {
			t.Fatalf("stock = %q, want %q", got, want)
		}
	}

	decode[adminCategoryResponse](t, api.admin(http.MethodPatch, path, `{"quota":12}`), http.StatusOK)
	stock("")
	decode[adminEventResponse](t, api.admin(http.MethodPost, "/admin/events/"+e.ID+"/publish", ""), http.StatusOK)
	stock("12")

	err := booking.NewStock(api.rdb).Hold(t.Context(), booking.Hold{OrderID: uuid.NewV7(), EventID: e.ID, UserID: uuid.NewV7(), Items: map[string]int{c.ID: 4}})
	if err != nil {
		t.Fatal(err)
	}
	decode[adminCategoryResponse](t, api.admin(http.MethodPatch, path, `{"quota":15}`), http.StatusOK)
	stock("11")
	decode[adminCategoryResponse](t, api.admin(http.MethodPatch, path, `{"name":"B"}`), http.StatusOK)
	stock("11")
	wantError(t, api.admin(http.MethodPatch, path, `{"quota":3}`), http.StatusConflict, "quota_below_held")
	stock("11")
	if got := decode[adminCategoryResponse](t, api.admin(http.MethodPatch, path, `{"quota":4}`), http.StatusOK); got.Quota != 4 {
		t.Fatalf("quota = %d", got.Quota)
	}
	stock("0")

	api.exec(`ALTER TABLE ticket_categories ADD CONSTRAINT no_twenty CHECK (quota <> 20)`)
	wantError(t, api.admin(http.MethodPatch, path, `{"quota":20}`), http.StatusInternalServerError, "internal_error")
	stock("0")
}
