package payment_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/payment"
	"github.com/AgnesFau/queuetix/api/internal/platform/jobqueue"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
	"github.com/AgnesFau/queuetix/api/internal/server"
	"github.com/AgnesFau/queuetix/api/internal/testshop"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

type fakeProvider struct {
	mu   sync.Mutex
	sent []payment.Transaction
	err  error
}

func (p *fakeProvider) Name() string { return "fake" }

func (p *fakeProvider) CreateTransaction(_ context.Context, t payment.Transaction) (payment.Checkout, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return payment.Checkout{}, p.err
	}
	p.sent = append(p.sent, t)
	return payment.Checkout{Token: uuid.NewV7(), RedirectURL: "https://pay.test"}, nil
}

func (p *fakeProvider) ParseNotification([]byte) (payment.Notification, error) {
	return payment.Notification{}, payment.ErrInvalidNotification
}

type shop struct {
	*testshop.Shop
	orders *booking.Service
	router *gin.Engine
	tokens *auth.TokenIssuer
}

func newShop(t *testing.T, provider payment.PaymentProvider, price int64, quota int) *shop {
	t.Helper()
	base := testshop.New(t, price, quota)
	router, err := server.NewRouter(slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &shop{
		Shop: base, router: router, tokens: auth.NewTokenIssuer("0123456789abcdef0123456789abcdef"),
		orders: booking.NewService(booking.NewRepo(base.Pool), base.Stock, ticket.Issuer{}, jobqueue.New(base.Redis, jobqueue.TicketEmails)),
	}
	payment.NewHandler(payment.NewService(payment.NewRepo(base.Pool), s.orders, base.Redis, provider, "https://shop.test/")).
		Routes(router, auth.RequireUser(s.tokens))
	return s
}

func (s *shop) post(user, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if user != "" {
		token, err := s.tokens.Issue(user, auth.RoleUser)
		if err != nil {
			s.T.Error(err)
		}
		req.AddCookie(&http.Cookie{Name: auth.AccessCookie, Value: token})
	}
	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	return rec
}

func (s *shop) pay(user, orderID string) *httptest.ResponseRecorder {
	return s.post(user, "/orders/"+orderID+"/pay", "")
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || !strings.Contains(rec.Body.String(), `"code":"`+code+`"`) {
		t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, status, code)
	}
}

func decodeCheckout(t *testing.T, rec *httptest.ResponseRecorder) payment.Checkout {
	t.Helper()
	var c payment.Checkout
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	return c
}
