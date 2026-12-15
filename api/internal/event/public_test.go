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

func TestPublicEventDetail(t *testing.T) {
	api := newTestAPI(t)
	draft := api.createEvent()
	published := api.publishedEvent()

	got := decode[publicDetailResponse](t, api.as("", http.MethodGet, "/events/"+published.Slug, ""), http.StatusOK)
	if got.ID != published.ID || !got.SaleOpensAt.Equal(published.SaleOpensAt) {
		t.Fatalf("event = %+v", got)
	}
	if len(got.Categories) != 2 || got.Categories[0].Name != "VIP" || got.Categories[1].Price != 500000 {
		t.Fatalf("categories = %+v", got.Categories)
	}

	for _, slug := range []string{draft.Slug, "nope", "a%00b", "UPPER", strings.Repeat("a", 500)} {
		wantError(t, api.as("", http.MethodGet, "/events/"+slug, ""), http.StatusNotFound, "event_not_found")
	}
}
