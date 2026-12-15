package event

import (
	"net/http"
	"strings"
	"testing"
)

type publicList struct {
	Events []publicEventResponse `json:"events"`
}

func TestPublicListEvents(t *testing.T) {
	api := newTestAPI(t)
	if rec := api.as("", http.MethodGet, "/events", ""); rec.Code != http.StatusOK || rec.Body.String() != `{"events":[]}` {
		t.Fatalf("empty list: %d %s", rec.Code, rec.Body)
	}
	api.createEvent()
	published := api.publishedEvent()

	rec := api.as("", http.MethodGet, "/events", "")

	got := decode[publicList](t, rec, http.StatusOK).Events
	if len(got) != 1 || got[0].ID != published.ID || got[0].Slug != published.Slug {
		t.Fatalf("events = %+v", got)
	}
	if strings.Contains(rec.Body.String(), "admission_rate") {
		t.Fatal("public list exposes admin fields")
	}
}
