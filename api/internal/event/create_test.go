package event

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/auth"
)

func TestCreateEvent(t *testing.T) {
	api := newTestAPI(t)

	first := api.createEvent()
	second := api.createEvent()

	if first.Status != StatusDraft || first.Slug != "konser-senja" || first.AdmissionRate != 200 || first.ID == "" {
		t.Fatalf("event = %+v", first)
	}
	if second.Slug == first.Slug || !strings.HasPrefix(second.Slug, "konser-senja-") {
		t.Fatalf("second slug = %q", second.Slug)
	}
}

func TestCreateEventAccess(t *testing.T) {
	api := newTestAPI(t)
	wantError(t, api.as("", http.MethodPost, "/admin/events", eventBody(nil)), http.StatusUnauthorized, "unauthorized")
	wantError(t, api.as(auth.RoleUser, http.MethodPost, "/admin/events", eventBody(nil)), http.StatusForbidden, "forbidden")
}

func TestCreateEventValidation(t *testing.T) {
	api := newTestAPI(t)
	now := time.Now()
	tests := []struct {
		name    string
		changes map[string]any
	}{
		{"blank name", map[string]any{"name": " "}},
		{"missing venue", map[string]any{"venue": nil}},
		{"missing date", map[string]any{"starts_at": nil}},
		{"bad date", map[string]any{"starts_at": "besok"}},
		{"closes before it opens", map[string]any{"sale_closes_at": now}},
		{"closes after the show starts", map[string]any{"sale_closes_at": now.Add(100 * time.Hour)}},
		{"zero admission rate", map[string]any{"admission_rate": 0}},
		{"huge admission rate", map[string]any{"admission_rate": 1_000_000}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantError(t, api.admin(http.MethodPost, "/admin/events", eventBody(tt.changes)), http.StatusBadRequest, "invalid_request")
		})
	}
}

func TestSlugify(t *testing.T) {
	tests := map[string]string{
		"Konser  Senja: Live!":    "konser-senja-live",
		"--A--":                   "a",
		"日本":                      "event",
		strings.Repeat("ab ", 50): strings.TrimSuffix(strings.Repeat("ab-", 20), "-"),
	}
	for in, want := range tests {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}
