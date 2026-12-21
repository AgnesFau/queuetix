package metrics

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func scrape(t *testing.T, reg *Registry) string {
	t.Helper()
	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain; version=0.0.4") {
		t.Fatalf("content type = %q", ct)
	}
	return rec.Body.String()
}

func TestExposition(t *testing.T) {
	tests := []struct {
		name  string
		setup func(reg *Registry)
		want  string
	}{
		{
			name: "counter",
			setup: func(reg *Registry) {
				c := reg.Counter("jobs_total", "Jobs done.", "job")
				c.Inc("b")
				c.Add(2, "a")
				c.Inc("b")
			},
			want: "# HELP jobs_total Jobs done.\n# TYPE jobs_total counter\njobs_total{job=\"a\"} 2\njobs_total{job=\"b\"} 2\n",
		},
		{
			name: "gauge without labels",
			setup: func(reg *Registry) {
				g := reg.Gauge("temp", "Temperature.")
				g.Set(3.5)
				g.Add(-1)
			},
			want: "# HELP temp Temperature.\n# TYPE temp gauge\ntemp 2.5\n",
		},
		{
			name: "histogram",
			setup: func(reg *Registry) {
				h := reg.Histogram("lat", "Latency.", []float64{0.1, 1}, "route")
				h.Observe(0.05, "/x")
				h.Observe(0.1, "/x")
				h.Observe(0.5, "/x")
				h.Observe(3, "/x")
			},
			want: "# HELP lat Latency.\n# TYPE lat histogram\n" +
				"lat_bucket{route=\"/x\",le=\"0.1\"} 2\n" +
				"lat_bucket{route=\"/x\",le=\"1\"} 3\n" +
				"lat_bucket{route=\"/x\",le=\"+Inf\"} 4\n" +
				"lat_sum{route=\"/x\"} 3.65\n" +
				"lat_count{route=\"/x\"} 4\n",
		},
		{
			name: "label and help escaping",
			setup: func(reg *Registry) {
				reg.Counter("esc", "a\\b\nc", "v").Inc("q\"\\\n")
			},
			want: "# HELP esc a\\\\b\\nc\n# TYPE esc counter\nesc{v=\"q\\\"\\\\\\n\"} 1\n",
		},
		{
			name: "gauge func sorted",
			setup: func(reg *Registry) {
				reg.GaugeFunc("stock", "Stock left.", []string{"event"}, func(context.Context) ([]Sample, error) {
					return []Sample{{Labels: []string{"b"}, Value: 1}, {Labels: []string{"a"}, Value: 7}}, nil
				})
			},
			want: "# HELP stock Stock left.\n# TYPE stock gauge\nstock{event=\"a\"} 7\nstock{event=\"b\"} 1\n",
		},
		{
			name: "failing gauge func is left out",
			setup: func(reg *Registry) {
				reg.GaugeFunc("broken", "Broken.", nil, func(context.Context) ([]Sample, error) {
					return nil, errors.New("redis down")
				})
				reg.Gauge("ok", "Ok.").Set(1)
			},
			want: "# HELP ok Ok.\n# TYPE ok gauge\nok 1\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := NewRegistry(nil)
			tt.setup(reg)
			if got := scrape(t, reg); got != tt.want {
				t.Fatalf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestPanics(t *testing.T) {
	tests := []struct {
		name string
		fn   func(reg *Registry)
	}{
		{"duplicate name", func(reg *Registry) { reg.Counter("x", "x"); reg.Gauge("x", "x") }},
		{"wrong label count", func(reg *Registry) { reg.Counter("x", "x", "a").Inc() }},
		{"negative counter", func(reg *Registry) { reg.Counter("x", "x").Add(-1) }},
		{"unsorted buckets", func(reg *Registry) { reg.Histogram("x", "x", []float64{2, 1}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			tt.fn(NewRegistry(nil))
		})
	}
}

func TestConcurrentUpdates(t *testing.T) {
	reg := NewRegistry(nil)
	c := reg.Counter("hits", "Hits.", "route")
	h := reg.Histogram("lat", "Latency.", DefaultBuckets, "route")

	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			for range 100 {
				c.Inc("/a")
				h.Observe(0.01, "/a")
			}
			if i%10 == 0 {
				scrape(t, reg)
			}
		})
	}
	wg.Wait()

	out := scrape(t, reg)
	for _, want := range []string{"hits{route=\"/a\"} 5000\n", "lat_count{route=\"/a\"} 5000\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}
