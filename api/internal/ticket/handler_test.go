package ticket_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
	"github.com/AgnesFau/queuetix/api/internal/server"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

func (s *shop) get(user, path string) *httptest.ResponseRecorder {
	s.T.Helper()
	router, err := server.NewRouter(slog.New(slog.DiscardHandler), nil)
	if err != nil {
		s.T.Fatal(err)
	}
	tokens := auth.NewTokenIssuer(secret)
	ticket.NewHandler(ticket.NewService(ticket.NewRepo(s.Pool), ticket.NewSigner(secret))).Routes(router, auth.RequireUser(tokens))
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if user != "" {
		token, err := tokens.Issue(user, auth.RoleUser)
		if err != nil {
			s.T.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: auth.AccessCookie, Value: token})
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

type listedTicket struct {
	ID           string `json:"id"`
	OrderID      string `json:"order_id"`
	Code         string `json:"code"`
	Status       string `json:"status"`
	CategoryName string `json:"category_name"`
	Event        struct {
		ID   string `json:"id"`
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"event"`
}

func (s *shop) tickets(user string) []listedTicket {
	s.T.Helper()
	rec := s.get(user, "/me/tickets")
	var out struct {
		Tickets []listedTicket `json:"tickets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != http.StatusOK || err != nil || out.Tickets == nil {
		s.T.Fatalf("list tickets: %d %s %v", rec.Code, rec.Body, err)
	}
	return out.Tickets
}

func TestListMyTickets(t *testing.T) {
	s := newShop(t)
	buyer, other := s.User(), s.User()
	if rec := s.get("", "/me/tickets"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", rec.Code)
	}
	if got := s.tickets(buyer); len(got) != 0 {
		t.Fatalf("tickets before buying: %+v", got)
	}

	orderID := s.paidOrder(buyer, 2)
	s.paidOrder(other, 1)
	s.Order(s.orders, buyer, 1)

	got := s.tickets(buyer)
	if len(got) != 2 || got[0].ID == got[1].ID || got[0].Code == got[1].Code {
		t.Fatalf("tickets = %+v", got)
	}
	for _, ticket := range got {
		if ticket.OrderID != orderID || ticket.Status != "VALID" || ticket.CategoryName != "VIP" ||
			ticket.Event.ID != s.Event.ID || ticket.Event.Slug != s.Event.Slug || ticket.Event.Name != "Konser" {
			t.Errorf("ticket = %+v", ticket)
		}
	}
}

func TestTicketQR(t *testing.T) {
	s := newShop(t)
	buyer, other := s.User(), s.User()
	s.paidOrder(buyer, 1)
	id := s.tickets(buyer)[0].ID
	path := "/tickets/" + id + "/qr"

	rec := s.get(buyer, path)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("qr: %d %v", rec.Code, rec.Header())
	}
	token, err := ticket.NewSigner(secret).Sign(id, s.Event.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want, err := ticket.QRCode(token); err != nil || !bytes.Equal(rec.Body.Bytes(), want) {
		t.Fatalf("the image does not hold the ticket token (%v)", err)
	}

	for name, tt := range map[string]struct {
		user, path string
		want       int
	}{
		"anonymous":      {"", path, http.StatusUnauthorized},
		"another user":   {other, path, http.StatusNotFound},
		"unknown ticket": {buyer, "/tickets/" + uuid.NewV7() + "/qr", http.StatusNotFound},
		"not an ID":      {buyer, "/tickets/x/qr", http.StatusNotFound},
	} {
		if rec := s.get(tt.user, tt.path); rec.Code != tt.want {
			t.Errorf("%s: %d, want %d", name, rec.Code, tt.want)
		}
	}
}
