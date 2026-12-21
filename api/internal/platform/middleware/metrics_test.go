package middleware

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/metrics"
)

func TestMetrics(t *testing.T) {
	reg := metrics.NewRegistry(nil)
	r := gin.New()
	r.Use(Recovery(slog.New(slog.DiscardHandler)), Metrics(reg))
	r.GET("/events/:slug", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.POST("/orders", func(c *gin.Context) { c.Status(http.StatusConflict) })
	r.GET("/boom", func(*gin.Context) { panic("boom") })

	requests := []struct{ method, path string }{
		{http.MethodGet, "/events/a"},
		{http.MethodGet, "/events/b"},
		{http.MethodPost, "/orders"},
		{http.MethodGet, "/nope/123"},
		{"BREW", "/orders"},
		{http.MethodGet, "/boom"},
	}
	for _, req := range requests {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(req.method, req.path, nil))
	}

	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	out := rec.Body.String()

	tests := []struct {
		name string
		want string
	}{
		{"route template, not path", `http_requests_total{method="GET",route="/events/:slug",status="200"} 2`},
		{"status recorded", `http_requests_total{method="POST",route="/orders",status="409"} 1`},
		{"unknown path grouped", `http_requests_total{method="GET",route="unmatched",status="404"} 1`},
		{"unknown method grouped", `http_requests_total{method="OTHER",route="unmatched",status="404"} 1`},
		{"panic counted as 500", `http_requests_total{method="GET",route="/boom",status="500"} 1`},
		{"histogram per route", `http_request_duration_seconds_count{method="GET",route="/events/:slug"} 2`},
		{"histogram buckets", `http_request_duration_seconds_bucket{method="POST",route="/orders",le="+Inf"} 1`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(out, tt.want+"\n") {
				t.Fatalf("missing %q in:\n%s", tt.want, out)
			}
		})
	}
	if strings.Contains(out, "/events/a") {
		t.Fatalf("raw path leaked into labels:\n%s", out)
	}
}
