package ticket_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
	"github.com/AgnesFau/queuetix/api/internal/server"
	"github.com/AgnesFau/queuetix/api/internal/testshop"
	"github.com/AgnesFau/queuetix/api/internal/ticket"
)

func (s *shop) staffRouter() *gin.Engine {
	s.T.Helper()
	router, err := server.NewRouter(slog.New(slog.DiscardHandler), nil)
	if err != nil {
		s.T.Fatal(err)
	}
	h := ticket.NewHandler(ticket.NewService(ticket.NewRepo(s.Pool), ticket.NewSigner(secret)))
	h.StaffRoutes(router.Group("/", auth.RequireUser(auth.NewTokenIssuer(secret)), auth.RequireAdmin()))
	return router
}

func (s *shop) scanRequest(role, token string) *http.Request {
	s.T.Helper()
	body, err := json.Marshal(map[string]string{"token": token})
	if err != nil {
		s.T.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/tickets/validate", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	if role != "" {
		access, err := auth.NewTokenIssuer(secret).Issue(uuid.NewV7(), role)
		if err != nil {
			s.T.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: auth.AccessCookie, Value: access})
	}
	return req
}

func (s *shop) scan(role, token string) *httptest.ResponseRecorder {
	s.T.Helper()
	rec := httptest.NewRecorder()
	s.staffRouter().ServeHTTP(rec, s.scanRequest(role, token))
	return rec
}

func (s *shop) ticketToken(user string) (string, listedTicket) {
	s.T.Helper()
	t := s.tickets(user)[0]
	token, err := ticket.NewSigner(secret).Sign(t.ID, s.Event.ID)
	if err != nil {
		s.T.Fatal(err)
	}
	return token, t
}

func TestValidateTicket(t *testing.T) {
	s := newShop(t)
	buyer := s.User()
	s.paidOrder(buyer, 1)
	token, listed := s.ticketToken(buyer)

	rec := s.scan(auth.RoleAdmin, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("first scan: %d %s", rec.Code, rec.Body)
	}
	var got struct {
		TicketID     string `json:"ticket_id"`
		Code         string `json:"code"`
		Status       string `json:"status"`
		CategoryName string `json:"category_name"`
		EventName    string `json:"event_name"`
		HolderName   string `json:"holder_name"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.TicketID != listed.ID || got.Code != listed.Code || got.Status != "USED" || got.CategoryName != "VIP" || got.EventName != "Konser" || got.HolderName == "" {
		t.Errorf("admission = %+v", got)
	}
	if status := s.tickets(buyer)[0].Status; status != "USED" {
		t.Errorf("ticket status after scan = %s", status)
	}

	rec = s.scan(auth.RoleAdmin, token)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"ticket_already_used"`) {
		t.Fatalf("second scan: %d %s", rec.Code, rec.Body)
	}
}

func TestValidateTicketRejects(t *testing.T) {
	s := newShop(t)
	buyer := s.User()
	s.paidOrder(buyer, 1)
	token, listed := s.ticketToken(buyer)

	forged, err := ticket.NewSigner("another-secret-0123456789abcdef0123").Sign(listed.ID, s.Event.ID)
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := ticket.NewSigner(secret).Sign(uuid.NewV7(), s.Event.ID)
	if err != nil {
		t.Fatal(err)
	}
	otherEvent, err := ticket.NewSigner(secret).Sign(listed.ID, uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		role  string
		token string
		want  int
		code  string
	}{
		{"anonymous", "", token, http.StatusUnauthorized, ""},
		{"buyer is not staff", auth.RoleUser, token, http.StatusForbidden, ""},
		{"not a ticket token", auth.RoleAdmin, "hello", http.StatusBadRequest, "invalid_ticket"},
		{"signed with another secret", auth.RoleAdmin, forged, http.StatusBadRequest, "invalid_ticket"},
		{"ticket that does not exist", auth.RoleAdmin, unknown, http.StatusNotFound, "ticket_not_found"},
		{"ticket presented for another event", auth.RoleAdmin, otherEvent, http.StatusNotFound, "ticket_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := s.scan(tt.role, tt.token)
			if rec.Code != tt.want || (tt.code != "" && !strings.Contains(rec.Body.String(), `"code":"`+tt.code+`"`)) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, tt.want, tt.code)
			}
		})
	}
	if status := testshop.Value[string](s.Shop, `SELECT status FROM tickets`); status != "VALID" {
		t.Errorf("a rejected scan changed the ticket to %s", status)
	}
}

func TestConcurrentScansAdmitOnce(t *testing.T) {
	s := newShop(t)
	buyer := s.User()
	s.paidOrder(buyer, 1)
	token, _ := s.ticketToken(buyer)

	const scanners = 10
	router := s.staffRouter()
	requests := make([]*http.Request, scanners)
	for i := range requests {
		requests[i] = s.scanRequest(auth.RoleAdmin, token)
	}
	codes := make([]int, scanners)
	var wg sync.WaitGroup
	for i, req := range requests {
		wg.Go(func() {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			codes[i] = rec.Code
		})
	}
	wg.Wait()

	admitted, rejected := 0, 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			admitted++
		case http.StatusConflict:
			rejected++
		}
	}
	if admitted != 1 || rejected != scanners-1 {
		t.Fatalf("codes = %v, want one 200 and %d × 409", codes, scanners-1)
	}
}
