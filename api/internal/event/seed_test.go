package event

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestSeedDemo(t *testing.T) {
	api := newTestAPI(t)
	for range 2 {
		if _, err := api.svc.SeedDemo(context.Background(), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	events := decode[adminList](t, api.admin(http.MethodGet, "/admin/events", ""), http.StatusOK).Events
	if len(events) != 3 {
		t.Fatalf("events = %d, want 3", len(events))
	}
	categories := 0
	for _, e := range events {
		if e.Status != StatusPublished {
			t.Errorf("%s is %s", e.Slug, e.Status)
		}
		categories += len(e.Categories)
	}
	if categories != 5 {
		t.Fatalf("categories = %d, want 5", categories)
	}
}
