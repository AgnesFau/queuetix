package idempotency

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/testredis"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

type fixture struct {
	router *gin.Engine
	calls  atomic.Int32
	user   string
}

func newFixture(t *testing.T, handler func(c *gin.Context, call int32)) *fixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	f := &fixture{router: gin.New(), user: uuid.NewV7()}
	f.router.Use(gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ any) { c.AbortWithStatus(http.StatusInternalServerError) }))
	f.router.POST("/do", Middleware(testredis.New(t), func(c *gin.Context) string { return c.GetHeader("X-User") }), func(c *gin.Context) {
		handler(c, f.calls.Add(1))
	})
	return f
}

func (f *fixture) post(user, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/do", strings.NewReader(body))
	req.Header.Set("X-User", user)
	req.Header.Set(Header, key)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func created(c *gin.Context, call int32) {
	c.JSON(http.StatusCreated, gin.H{"call": call, "key": Key(c)})
}

func TestRepeatedRequestGetsTheSameResponse(t *testing.T) {
	f := newFixture(t, created)
	first, second := f.post(f.user, "k1", `{}`), f.post(f.user, "k1", `{}`)

	if first.Code != http.StatusCreated || first.Body.String() != `{"call":1,"key":"k1"}` {
		t.Fatalf("first: %d %s", first.Code, first.Body)
	}
	if second.Code != first.Code || second.Body.String() != first.Body.String() || second.Header().Get("Content-Type") != first.Header().Get("Content-Type") {
		t.Fatalf("second: %d %s", second.Code, second.Body)
	}
	if first.Header().Get(ReplayedHeader) != "" || second.Header().Get(ReplayedHeader) != "true" {
		t.Fatal("only the second response must be marked as replayed")
	}
	if f.calls.Load() != 1 {
		t.Fatalf("handler ran %d times", f.calls.Load())
	}
}

func TestKeysAreSeparatePerUserAndKey(t *testing.T) {
	f := newFixture(t, created)
	f.post(f.user, "k1", `{}`)
	f.post(f.user, "k2", `{}`)
	f.post(uuid.NewV7(), "k1", `{}`)
	if f.calls.Load() != 3 {
		t.Fatalf("handler ran %d times, want 3", f.calls.Load())
	}
}

func TestSameKeyWithAnotherBody(t *testing.T) {
	f := newFixture(t, created)
	f.post(f.user, "k1", `{"a":1}`)
	rec := f.post(f.user, "k1", `{"a":2}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "idempotency_key_reused") {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestInvalidKey(t *testing.T) {
	f := newFixture(t, created)
	for _, key := range []string{"", "a b", "a:b", strings.Repeat("a", 101)} {
		if rec := f.post(f.user, key, `{}`); rec.Code != http.StatusBadRequest {
			t.Errorf("key %.20q: %d", key, rec.Code)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("handler ran with an invalid key")
	}
}

func TestConcurrentRequestsRunTheHandlerOnce(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	f := newFixture(t, func(c *gin.Context, call int32) {
		close(started)
		<-finish
		created(c, call)
	})
	first := make(chan *httptest.ResponseRecorder)
	go func() { first <- f.post(f.user, "k1", `{}`) }()
	<-started

	const twins = 20
	results := make(chan *httptest.ResponseRecorder, twins)
	for range twins {
		go func() { results <- f.post(f.user, "k1", `{}`) }()
	}
	for range twins {
		if rec := <-results; rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "request_in_progress") {
			t.Errorf("twin: %d %s", rec.Code, rec.Body)
		}
	}
	close(finish)
	if rec := <-first; rec.Code != http.StatusCreated {
		t.Fatalf("first: %d %s", rec.Code, rec.Body)
	}
	if rec := f.post(f.user, "k1", `{}`); rec.Code != http.StatusCreated || f.calls.Load() != 1 {
		t.Fatalf("after finishing: %d, handler ran %d times", rec.Code, f.calls.Load())
	}
}

func TestFailedRequestCanBeRetried(t *testing.T) {
	failures := map[string]func(c *gin.Context){
		"error response": func(c *gin.Context) { c.JSON(http.StatusConflict, gin.H{"code": "sold_out"}) },
		"panic":          func(*gin.Context) { panic(fmt.Errorf("boom")) },
	}
	for name, fail := range failures {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, func(c *gin.Context, call int32) {
				if call == 1 {
					fail(c)
					return
				}
				created(c, call)
			})
			if rec := f.post(f.user, "k1", `{}`); rec.Code < 400 {
				t.Fatalf("first: %d", rec.Code)
			}
			if rec := f.post(f.user, "k1", `{}`); rec.Code != http.StatusCreated {
				t.Fatalf("retry: %d %s", rec.Code, rec.Body)
			}
		})
	}
}
