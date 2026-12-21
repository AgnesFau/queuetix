package payment_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/payment"
	"github.com/AgnesFau/queuetix/api/internal/testshop"
)

const mockKey = "mock-key-0123456789abcdef0123456789"

func TestMockNotification(t *testing.T) {
	mock := payment.NewMock(mockKey)
	tests := []struct {
		status  string
		outcome payment.Outcome
	}{
		{"settlement", payment.OutcomePaid},
		{"pending", payment.OutcomeNone},
		{"deny", payment.OutcomeNone},
		{"cancel", payment.OutcomeFailed},
		{"expire", payment.OutcomeFailed},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			body, err := payment.SignMockNotification(mockKey, "order-1", 900_000, tt.status)
			if err != nil {
				t.Fatal(err)
			}
			n, err := mock.ParseNotification(body)
			if err != nil {
				t.Fatal(err)
			}
			want := payment.Notification{OrderID: "order-1", TransactionID: "mock-order-1", Status: tt.status, Amount: 900_000, Outcome: tt.outcome}
			if n != want {
				t.Errorf("got %+v, want %+v", n, want)
			}
		})
	}
}

func TestMockRejectsBadNotifications(t *testing.T) {
	mock := payment.NewMock(mockKey)
	otherKey, err := payment.SignMockNotification("another-key-0123456789abcdef012345", "order-1", 900_000, "settlement")
	if err != nil {
		t.Fatal(err)
	}
	valid, err := payment.SignMockNotification(mockKey, "order-1", 900_000, "settlement")
	if err != nil {
		t.Fatal(err)
	}
	var tampered map[string]string
	if err := json.Unmarshal(valid, &tampered); err != nil {
		t.Fatal(err)
	}
	tampered["gross_amount"] = "1.00"
	tamperedBody, err := json.Marshal(tampered)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		body []byte
		want error
	}{
		{"signed with another key", otherKey, payment.ErrInvalidSignature},
		{"amount changed after signing", tamperedBody, payment.ErrInvalidSignature},
		{"not json", []byte("nope"), payment.ErrInvalidNotification},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := mock.ParseNotification(tt.body); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
	if _, err := payment.SignMockNotification(mockKey, "order-1", 1, "refund"); err == nil {
		t.Error("unknown status was signed")
	}
}

func TestMockCheckoutNeedsNoMidtrans(t *testing.T) {
	checkout, err := payment.NewMock(mockKey).CreateTransaction(context.Background(), payment.Transaction{OrderID: "o1", FinishURL: "https://shop.test/orders/o1/result"})
	if err != nil {
		t.Fatal(err)
	}
	if checkout.RedirectURL != "https://shop.test/orders/o1/result" || checkout.ScriptURL != "" || checkout.Token == "" {
		t.Errorf("checkout = %+v", checkout)
	}
}

func TestMockPaysAnOrderEndToEnd(t *testing.T) {
	s := newShop(t, payment.NewMock(mockKey), 900_000, 10)
	user := s.User()
	order := s.Order(s.orders, user, 1)

	checkout := decodeCheckout(t, s.pay(user, order.ID))
	if checkout.Paid || checkout.ScriptURL != "" {
		t.Fatalf("checkout = %+v", checkout)
	}

	body, err := payment.SignMockNotification(mockKey, order.ID, 900_000, "settlement")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	codes := make([]int, 3)
	for i := range codes {
		wg.Go(func() {
			codes[i] = s.post("", "/payments/webhook", string(body)).Code
		})
	}
	wg.Wait()
	for i, code := range codes {
		if code != http.StatusOK {
			t.Errorf("webhook %d: status %d", i, code)
		}
	}

	if got := s.Status(order.ID); got != "PAID" {
		t.Errorf("status = %s, want PAID", got)
	}
	s.WantStock(9)
	s.wantHolds(0)
	s.wantPayments(1)
	if got := testshop.Value[string](s.Shop, `SELECT provider FROM payments`); got != "mock" {
		t.Errorf("provider = %q, want mock", got)
	}
}

func TestSimulatorPaysThroughTheWebhook(t *testing.T) {
	s := newShop(t, payment.NewMock(mockKey), 900_000, 10)
	order := s.Order(s.orders, s.User(), 1)
	srv := httptest.NewServer(s.router)
	t.Cleanup(srv.Close)
	sim := payment.NewSimulator(payment.NewRepo(s.Pool), mockKey, srv.URL+"/payments/webhook")

	code, _, err := sim.Send(context.Background(), order.ID, "settlement")
	if err != nil || code != http.StatusOK {
		t.Fatalf("send: %d %v", code, err)
	}
	if got := s.Status(order.ID); got != "PAID" {
		t.Errorf("status = %s, want PAID", got)
	}

	if _, _, err := sim.Send(context.Background(), "00000000-0000-0000-0000-000000000000", "settlement"); !errors.Is(err, payment.ErrOrderNotFound) {
		t.Errorf("unknown order: err = %v, want ErrOrderNotFound", err)
	}

	wrongKey := payment.NewSimulator(payment.NewRepo(s.Pool), "another-key-0123456789abcdef012345", srv.URL+"/payments/webhook")
	other := s.Order(s.orders, s.User(), 1)
	code, _, err = wrongKey.Send(context.Background(), other.ID, "settlement")
	if err != nil || code != http.StatusUnauthorized {
		t.Errorf("wrong key: %d %v, want 401", code, err)
	}
	if got := s.Status(other.ID); got != "PENDING" {
		t.Errorf("status after a wrongly signed webhook = %s, want PENDING", got)
	}
}
