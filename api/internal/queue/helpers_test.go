package queue_test

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/event"
	"github.com/AgnesFau/queuetix/api/internal/queue"
	"github.com/AgnesFau/queuetix/api/internal/server"
	"github.com/AgnesFau/queuetix/api/internal/testshop"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

type venue struct {
	*testshop.Shop
	queue    *queue.Service
	admitter *queue.Admitter
	router   *gin.Engine
	tokens   *auth.TokenIssuer
}

func newVenue(t *testing.T) *venue {
	t.Helper()
	base := testshop.New(t, 100_000, 10)
	router, err := server.NewRouter(slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatal(err)
	}
	v := &venue{
		Shop: base, router: router, tokens: auth.NewTokenIssuer("0123456789abcdef0123456789abcdef"),
		queue: queue.NewService(base.Events, base.Redis), admitter: queue.NewAdmitter(base.Events, base.Redis),
	}
	queue.NewHandler(v.queue).Routes(router, auth.RequireUser(v.tokens))
	return v
}

func (v *venue) newEvent(opensAt time.Time, rate, quota int) event.Event {
	v.T.Helper()
	ctx, price := v.T.Context(), int64(100_000)
	e, createErr := v.Events.Create(ctx, event.CreateInput{
		Name: "Konser", Venue: "GBK", SaleOpensAt: opensAt, SaleClosesAt: opensAt.Add(time.Hour),
		StartsAt: opensAt.Add(2 * time.Hour), AdmissionRate: &rate,
	})
	_, categoryErr := v.Events.CreateCategory(ctx, e.ID, event.CategoryInput{Name: "VIP", Price: &price, Quota: quota})
	e, publishErr := v.Events.Publish(ctx, e.ID)
	if err := errors.Join(createErr, categoryErr, publishErr); err != nil {
		v.T.Fatal(err)
	}
	return e
}

func (v *venue) join(e event.Event, now time.Time, users ...string) {
	v.T.Helper()
	for _, user := range users {
		if err := v.queue.Join(v.T.Context(), e.ID, user, now); err != nil {
			v.T.Fatal(err)
		}
	}
}

func (v *venue) admit(now time.Time) {
	v.T.Helper()
	if err := v.admitter.Admit(v.T.Context(), now); err != nil {
		v.T.Fatal(err)
	}
}

func (v *venue) do(user, method, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if user != "" {
		token, err := v.tokens.Issue(user, auth.RoleUser)
		if err != nil {
			v.T.Error(err)
		}
		req.AddCookie(&http.Cookie{Name: auth.AccessCookie, Value: token})
	}
	rec := httptest.NewRecorder()
	v.router.ServeHTTP(rec, req)
	return rec
}

func (v *venue) order(e event.Event) []string {
	v.T.Helper()
	users, err := v.Redis.ZRange(v.T.Context(), "queue:"+e.ID, 0, -1).Result()
	if err != nil {
		v.T.Fatal(err)
	}
	return users
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != status || body.Code != code {
		t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, status, code)
	}
}
