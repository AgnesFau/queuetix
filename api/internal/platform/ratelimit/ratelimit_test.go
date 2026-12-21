package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/testredis"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

func newRouter(t *testing.T, rules Rules) *gin.Engine {
	t.Helper()
	l := New(testredis.New(t), rules, func(c *gin.Context) string { return c.GetHeader("X-User") })
	r := gin.New()
	ok := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	r.GET("/queue/:event/status", l.Middleware(), ok)
	r.GET("/free", l.Middleware(), ok)
	return r
}

func call(r http.Handler, path, user string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-User", user)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestLimit(t *testing.T) {
	rules := Rules{RouteKey(http.MethodGet, "/queue/:event/status"): {Limit: 3, Window: 10 * time.Second}}

	tests := []struct {
		name  string
		calls []struct{ path, user string }
		want  []int
	}{
		{
			name:  "over the limit",
			calls: []struct{ path, user string }{{"/queue/a/status", "u1"}, {"/queue/a/status", "u1"}, {"/queue/a/status", "u1"}, {"/queue/a/status", "u1"}},
			want:  []int{204, 204, 204, 429},
		},
		{
			name:  "users counted apart",
			calls: []struct{ path, user string }{{"/queue/a/status", "u1"}, {"/queue/a/status", "u1"}, {"/queue/a/status", "u1"}, {"/queue/a/status", "u2"}},
			want:  []int{204, 204, 204, 204},
		},
		{
			name:  "events counted apart",
			calls: []struct{ path, user string }{{"/queue/a/status", "u1"}, {"/queue/a/status", "u1"}, {"/queue/a/status", "u1"}, {"/queue/b/status", "u1"}},
			want:  []int{204, 204, 204, 204},
		},
		{
			name:  "routes without a rule are free",
			calls: []struct{ path, user string }{{"/free", "u1"}, {"/free", "u1"}, {"/free", "u1"}, {"/free", "u1"}},
			want:  []int{204, 204, 204, 204},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRouter(t, rules)
			for i, c := range tt.calls {
				rec := call(r, c.path, c.user)
				if rec.Code != tt.want[i] {
					t.Fatalf("call %d: status = %d, want %d", i, rec.Code, tt.want[i])
				}
				if rec.Code == http.StatusTooManyRequests {
					if rec.Body.String() != `{"code":"rate_limited","message":"too many requests, try again shortly"}` {
						t.Fatalf("body = %s", rec.Body.String())
					}
					if ra := rec.Header().Get("Retry-After"); ra == "" || ra == "0" {
						t.Fatalf("Retry-After = %q", ra)
					}
				}
			}
		})
	}
}

func TestWindowResets(t *testing.T) {
	r := newRouter(t, Rules{RouteKey(http.MethodGet, "/queue/:event/status"): {Limit: 1, Window: time.Second}})
	if code := call(r, "/queue/a/status", "u1").Code; code != 204 {
		t.Fatalf("first = %d", code)
	}
	if code := call(r, "/queue/a/status", "u1").Code; code != 429 {
		t.Fatalf("second = %d", code)
	}
	time.Sleep(1100 * time.Millisecond)
	if code := call(r, "/queue/a/status", "u1").Code; code != 204 {
		t.Fatalf("after window = %d", code)
	}
}

func TestConcurrentRequests(t *testing.T) {
	const limit = 5
	r := newRouter(t, Rules{RouteKey(http.MethodGet, "/queue/:event/status"): {Limit: limit, Window: 10 * time.Second}})

	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if call(r, "/queue/a/status", "u1").Code == http.StatusNoContent {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if got := allowed.Load(); got != limit {
		t.Fatalf("allowed = %d, want %d", got, limit)
	}
}
