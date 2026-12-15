package event

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequireOpenSale(t *testing.T) {
	api := newTestAPI(t)
	published, draft := api.publishedEvent(), api.createEvent()
	api.router.POST("/guarded", NewHandler(api.svc).RequireOpenSale(), func(c *gin.Context) {
		body, _ := io.ReadAll(c.Request.Body)
		c.String(http.StatusOK, string(body))
	})
	body := `{"event_id":"` + published.ID + `"}`
	post := func(body string) (int, string) {
		rec := api.as("", http.MethodPost, "/guarded", body)
		return rec.Code, rec.Body.String()
	}

	tests := []struct {
		name, opens, closes, status string
		wantStatus                  int
		wantCode                    string
	}{
		{"before it opens", "1 second", "1 hour", StatusPublished, http.StatusForbidden, "sale_not_open"},
		{"open", "-1 second", "1 hour", StatusPublished, http.StatusOK, ""},
		{"after it closes", "-1 hour", "-1 second", StatusPublished, http.StatusForbidden, "sale_closed"},
		{"closed by the admin", "-1 hour", "1 hour", "CLOSED", http.StatusForbidden, "sale_closed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api.exec(`UPDATE events SET sale_opens_at = now() + $2::text::interval, sale_closes_at = now() + $3::text::interval, status = $4 WHERE id = $1`,
				published.ID, tt.opens, tt.closes, tt.status)
			status, got := post(body)
			if status != tt.wantStatus || !strings.Contains(got, tt.wantCode) {
				t.Fatalf("got %d %s, want %d %s", status, got, tt.wantStatus, tt.wantCode)
			}
			if tt.wantStatus == http.StatusOK && got != body {
				t.Fatalf("handler received %q, want the original body", got)
			}
		})
	}

	for body, want := range map[string]int{
		`{"event_id":"` + draft.ID + `"}`:  http.StatusNotFound,
		`{"event_id":"` + unknownID + `"}`: http.StatusNotFound,
		`{"event_id":"nope"}`:              http.StatusNotFound,
		`{}`:                               http.StatusNotFound,
		`nope`:                             http.StatusBadRequest,
		strings.Repeat(" ", 20<<10):        http.StatusBadRequest,
	} {
		if status, got := post(body); status != want {
			t.Errorf("body %.60q: got %d %s, want %d", body, status, got, want)
		}
	}
}
