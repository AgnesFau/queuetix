package booking_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/event"
	"github.com/AgnesFau/queuetix/api/internal/platform/idempotency"
	"github.com/AgnesFau/queuetix/api/internal/platform/jobqueue"
	"github.com/AgnesFau/queuetix/api/internal/platform/testdb"
	"github.com/AgnesFau/queuetix/api/internal/platform/testredis"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
	"github.com/AgnesFau/queuetix/api/internal/queue"
	"github.com/AgnesFau/queuetix/api/internal/server"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

type shop struct {
	t      *testing.T
	pool   *pgxpool.Pool
	rdb    *redis.Client
	router *gin.Engine
	tokens *auth.TokenIssuer
	events *event.Service
	event  event.Event
	vip    event.Category
	fest   event.Category

	admissions *queue.Admissions
	admitting  sync.Mutex
}

func newShop(t *testing.T, vipQuota, festQuota int) *shop {
	t.Helper()
	pool, rdb := testdb.New(t), testredis.New(t)
	router, err := server.NewRouter(slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokenIssuer("0123456789abcdef0123456789abcdef")
	stock := booking.NewStock(rdb)
	events := event.NewService(event.NewRepo(pool), stock)
	admissions := queue.NewAdmissions(rdb)
	userID := func(c *gin.Context) string { return auth.CurrentUser(c).UserID }
	booking.NewHandler(booking.NewService(booking.NewRepo(pool), stock, ticket.Issuer{}, jobqueue.New(rdb, jobqueue.TicketEmails))).
		Routes(router, auth.RequireUser(tokens), idempotency.Middleware(rdb, userID), admissions.Require(), event.NewHandler(events).RequireOpenSale())

	s := &shop{t: t, pool: pool, rdb: rdb, router: router, tokens: tokens, events: events, admissions: admissions}
	s.event, s.vip, s.fest = s.newEvent(vipQuota, festQuota)
	return s
}

func (s *shop) newEvent(vipQuota, festQuota int) (e event.Event, vip, fest event.Category) {
	s.t.Helper()
	ctx, now := context.Background(), time.Now()
	fail := func(err error) {
		if err != nil {
			s.t.Fatal(err)
		}
	}
	e, err := s.events.Create(ctx, event.CreateInput{
		Name: "Konser", Venue: "GBK", SaleOpensAt: now.Add(-time.Hour), SaleClosesAt: now.Add(time.Hour), StartsAt: now.Add(2 * time.Hour),
	})
	fail(err)
	price := func(p int64) *int64 { return &p }
	vip, err = s.events.CreateCategory(ctx, e.ID, event.CategoryInput{Name: "VIP", Price: price(900_000), Quota: vipQuota})
	fail(err)
	fest, err = s.events.CreateCategory(ctx, e.ID, event.CategoryInput{Name: "Festival", Price: price(400_000), Quota: festQuota})
	fail(err)
	e, err = s.events.Publish(ctx, e.ID)
	fail(err)
	return e, vip, fest
}

func (s *shop) newUsers(n int) []string {
	s.t.Helper()
	rows, err := s.pool.Query(context.Background(),
		`INSERT INTO users (email, name) SELECT uuidv7() || '@x.test', 'U' FROM generate_series(1, $1) RETURNING id::text`, n)
	if err != nil {
		s.t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			s.t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if rows.Err() != nil || len(ids) != n {
		s.t.Fatalf("created %d users: %v", len(ids), rows.Err())
	}
	return ids
}

func (s *shop) do(user, method, path, key, body string) *httptest.ResponseRecorder {
	return s.send(user, key, httptest.NewRequest(method, path, strings.NewReader(body)))
}

func (s *shop) order(user, token, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(body))
	req.Header.Set(queue.AdmissionHeader, token)
	return s.send(user, key, req)
}

func (s *shop) checkout(user, key, body string) *httptest.ResponseRecorder {
	var in struct {
		EventID string `json:"event_id"`
	}
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		s.t.Error(err)
	}
	return s.order(user, s.admit(in.EventID, user), key, body)
}

func (s *shop) admit(eventID, user string) string {
	s.admitting.Lock()
	defer s.admitting.Unlock()
	ctx := context.Background()
	if token, err := s.rdb.Get(ctx, "admitted:"+eventID+":"+user).Result(); err == nil {
		return token
	}
	token, err := s.admissions.Issue(ctx, eventID, user)
	if err != nil {
		s.t.Error(err)
	}
	return token
}

func (s *shop) send(user, key string, req *http.Request) *httptest.ResponseRecorder {
	if user != "" {
		token, err := s.tokens.Issue(user, auth.RoleUser)
		if err != nil {
			s.t.Error(err)
		}
		req.AddCookie(&http.Cookie{Name: auth.AccessCookie, Value: token})
	}
	if key != "" {
		req.Header.Set(idempotency.Header, key)
	}
	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	return rec
}

func (s *shop) body(vip, fest int) string {
	var items []string
	if vip != 0 {
		items = append(items, fmt.Sprintf(`{"category_id":%q,"quantity":%d}`, s.vip.ID, vip))
	}
	if fest != 0 {
		items = append(items, fmt.Sprintf(`{"category_id":%q,"quantity":%d}`, s.fest.ID, fest))
	}
	return fmt.Sprintf(`{"event_id":%q,"items":[%s]}`, s.event.ID, strings.Join(items, ","))
}

func (s *shop) buy(user string, vip, fest int) *httptest.ResponseRecorder {
	return s.checkout(user, uuid.NewV7(), s.body(vip, fest))
}

type order struct {
	ID          string    `json:"id"`
	EventID     string    `json:"event_id"`
	Status      string    `json:"status"`
	TotalAmount int64     `json:"total_amount"`
	ExpiresAt   time.Time `json:"expires_at"`
	Items       []struct {
		CategoryID string `json:"category_id"`
		Quantity   int    `json:"quantity"`
		UnitPrice  int64  `json:"unit_price"`
	} `json:"items"`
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
	got := decode[struct {
		Code string `json:"code"`
	}](t, rec, status)
	if got.Code != code {
		t.Fatalf("code = %q, want %q: %s", got.Code, code, rec.Body)
	}
}

func (s *shop) wantStock(vip, fest int) {
	s.t.Helper()
	for id, want := range map[string]int{s.vip.ID: vip, s.fest.ID: fest} {
		got, err := s.rdb.Get(context.Background(), "stock:"+s.event.ID+":"+id).Int()
		if err != nil || got != want {
			s.t.Errorf("stock = %d (%v), want %d", got, err, want)
		}
	}
}

func (s *shop) count(sql string, args ...any) int {
	s.t.Helper()
	var n int
	if err := s.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func (s *shop) exec(sql string, args ...any) {
	s.t.Helper()
	if _, err := s.pool.Exec(context.Background(), sql, args...); err != nil {
		s.t.Fatal(err)
	}
}
