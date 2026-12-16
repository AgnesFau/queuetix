package payment_test

import (
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AgnesFau/queuetix/api/internal/payment"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
	"github.com/AgnesFau/queuetix/api/internal/testshop"
)

const serverKey = "server-key"

func newWebhookShop(t *testing.T, quota int) *shop {
	t.Helper()
	return newShop(t, payment.NewMidtrans(payment.MidtransConfig{ServerKey: serverKey}), 900_000, quota)
}

func notification(orderID, status string) map[string]string {
	n := map[string]string{
		"order_id": orderID, "transaction_id": "txn-" + orderID, "transaction_status": status,
		"status_code": "200", "gross_amount": "900000.00",
	}
	if status == "pending" {
		n["status_code"] = "201"
	}
	return sign(n)
}

func sign(n map[string]string) map[string]string {
	sum := sha512.Sum512([]byte(n["order_id"] + n["status_code"] + n["gross_amount"] + serverKey))
	n["signature_key"] = hex.EncodeToString(sum[:])
	return n
}

func (s *shop) notify(n map[string]string) *httptest.ResponseRecorder {
	body, err := json.Marshal(n)
	if err != nil {
		s.T.Error(err)
	}
	return s.post("", "/payments/webhook", string(body))
}

func (s *shop) mustNotify(n map[string]string) {
	s.T.Helper()
	if rec := s.notify(n); rec.Code != http.StatusOK {
		s.T.Errorf("webhook: %d %s", rec.Code, rec.Body)
	}
}

func TestWebhookVerification(t *testing.T) {
	s := newWebhookShop(t, 10)
	order := s.Order(s.orders, s.User(), 1)
	with := func(key, value string, signed bool) map[string]string {
		n := notification(order.ID, "settlement")
		n[key] = value
		if signed {
			return sign(n)
		}
		return n
	}

	tests := []struct {
		name   string
		body   map[string]string
		status int
		code   string
	}{
		{"wrong signature", with("signature_key", "00", false), http.StatusUnauthorized, "invalid_signature"},
		{"no signature", with("signature_key", "", false), http.StatusUnauthorized, "invalid_signature"},
		{"changed amount", with("gross_amount", "1.00", false), http.StatusUnauthorized, "invalid_signature"},
		{"changed order", with("order_id", uuid.NewV7(), false), http.StatusUnauthorized, "invalid_signature"},
		{"signed but other amount", with("gross_amount", "1.00", true), http.StatusUnauthorized, "amount_mismatch"},
		{"signed with cents", with("gross_amount", "900000.50", true), http.StatusBadRequest, "invalid_request"},
		{"signed without transaction", with("transaction_id", "", true), http.StatusBadRequest, "invalid_request"},
		{"unknown order", with("order_id", uuid.NewV7(), true), http.StatusNotFound, "order_not_found"},
		{"dashboard test order", with("order_id", "payment_notif_test_1", true), http.StatusNotFound, "order_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { wantError(t, s.notify(tt.body), tt.status, tt.code) })
	}
	t.Run("not JSON", func(t *testing.T) {
		wantError(t, s.post("", "/payments/webhook", "{"), http.StatusBadRequest, "invalid_request")
	})
	t.Run("valid", func(t *testing.T) { s.mustNotify(with("gross_amount", "900000", true)) })
}

func TestWebhookAsksForARetryWhenTheDatabaseIsDown(t *testing.T) {
	s := newWebhookShop(t, 10)
	order := s.Order(s.orders, s.User(), 1)
	s.Pool.Close()
	wantError(t, s.notify(notification(order.ID, "settlement")), http.StatusServiceUnavailable, "unavailable")
}

func TestWebhookWithoutProvider(t *testing.T) {
	s := newShop(t, nil, 900_000, 10)
	wantError(t, s.post("", "/payments/webhook", "{}"), http.StatusServiceUnavailable, "payment_unavailable")
}

func (s *shop) wantPayments(want int) {
	s.T.Helper()
	if got := testshop.Value[int](s.Shop, `SELECT count(*) FROM payments`); got != want {
		s.T.Errorf("%d payment rows, want %d", got, want)
	}
}

func TestWebhookLog(t *testing.T) {
	s := newWebhookShop(t, 10)
	order := s.Order(s.orders, s.User(), 1)

	s.mustNotify(notification(order.ID, "pending"))
	s.wantPayments(1)
	for range 3 {
		s.mustNotify(notification(order.ID, "settlement"))
	}
	s.wantPayments(2)

	bad := notification(order.ID, "cancel")
	bad["signature_key"] = "00"
	wantError(t, s.notify(bad), http.StatusUnauthorized, "invalid_signature")
	s.wantPayments(2)

	got := testshop.Value[string](s.Shop,
		`SELECT concat_ws(' ', order_id, provider, provider_txn_id, raw_payload->>'gross_amount') FROM payments WHERE transaction_status = 'settlement'`)
	if want := order.ID + " midtrans txn-" + order.ID + " 900000.00"; got != want {
		t.Fatalf("stored %q, want %q", got, want)
	}
}
