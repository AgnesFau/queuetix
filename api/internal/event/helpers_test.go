package event

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/testdb"
	"github.com/AgnesFau/queuetix/api/internal/platform/testredis"
	"github.com/AgnesFau/queuetix/api/internal/server"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

type testAPI struct {
	t      *testing.T
	pool   *pgxpool.Pool
	rdb    *redis.Client
	svc    *Service
	router *gin.Engine
	tokens *auth.TokenIssuer
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	pool := testdb.New(t)
	router, err := server.NewRouter(slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokenIssuer("0123456789abcdef0123456789abcdef")
	rdb := testredis.New(t)
	svc := NewService(NewRepo(pool), booking.NewStock(rdb))
	h := NewHandler(svc)
	h.PublicRoutes(router)
	h.AdminRoutes(router.Group("/admin", auth.RequireUser(tokens), auth.RequireAdmin()))
	return &testAPI{t: t, pool: pool, rdb: rdb, svc: svc, router: router, tokens: tokens}
}

func (a *testAPI) as(role, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if role != "" {
		token, err := a.tokens.Issue("00000000-0000-7000-8000-000000000001", role)
		if err != nil {
			a.t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: auth.AccessCookie, Value: token})
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func (a *testAPI) admin(method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.as(auth.RoleAdmin, method, path, body)
}

func (a *testAPI) exec(sql string, args ...any) {
	a.t.Helper()
	if _, err := a.pool.Exec(context.Background(), sql, args...); err != nil {
		a.t.Fatal(err)
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	var v T
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", rec.Code, wantStatus, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	body := decode[struct {
		Code string `json:"code"`
	}](t, rec, status)
	if body.Code != code {
		t.Fatalf("code = %q, want %q: %s", body.Code, code, rec.Body)
	}
}

func eventBody(changes map[string]any) string {
	now := time.Now().Truncate(time.Second)
	body := map[string]any{
		"name": "Konser Senja", "venue": "GBK Jakarta",
		"starts_at":      now.Add(72 * time.Hour),
		"sale_opens_at":  now.Add(time.Hour),
		"sale_closes_at": now.Add(48 * time.Hour),
	}
	for k, v := range changes {
		if v == nil {
			delete(body, k)
		} else {
			body[k] = v
		}
	}
	b, _ := json.Marshal(body)
	return string(b)
}

func (a *testAPI) createEvent() adminEventResponse {
	a.t.Helper()
	return decode[adminEventResponse](a.t, a.admin(http.MethodPost, "/admin/events", eventBody(nil)), http.StatusCreated)
}
