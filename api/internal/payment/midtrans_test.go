package payment

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

func TestCreateTransaction(t *testing.T) {
	var got map[string]any
	snap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		if r.Method != http.MethodPost || r.URL.Path != "/snap/v1/transactions" || user != "server-key" || password != "" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"token":"tok","redirect_url":"https://snap.test/tok"}`)
	}))
	defer snap.Close()

	m := NewMidtrans(MidtransConfig{ServerKey: "server-key", ClientKey: "client-key", SnapURL: snap.URL + "/"})
	checkout, err := m.CreateTransaction(t.Context(), Transaction{
		OrderID: "o1", Amount: 900_000, StartsAt: time.Date(2026, 12, 16, 20, 0, 5, 0, time.UTC),
		Duration: 9 * time.Minute, FinishURL: "https://shop.test/done",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Checkout{Token: "tok", RedirectURL: "https://snap.test/tok", ScriptURL: snap.URL + "/snap/snap.js", ClientKey: "client-key"}
	if checkout != want {
		t.Fatalf("got %+v, want %+v", checkout, want)
	}
	sent, _ := json.Marshal(got)
	wantSent := `{"callbacks":{"finish":"https://shop.test/done"},` +
		`"expiry":{"duration":9,"start_time":"2026-12-17 03:00:05 +0700","unit":"minute"},` +
		`"transaction_details":{"gross_amount":900000,"order_id":"o1"}}`
	if string(sent) != wantSent {
		t.Fatalf("sent %s, want %s", sent, wantSent)
	}
}

func TestCreateTransactionFailures(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{"rejected", http.StatusBadRequest, `{"error_messages":["order_id sudah digunakan"]}`, "status 400: order_id sudah digunakan"},
		{"not JSON", http.StatusBadGateway, `<html>`, "status 502"},
		{"broken success", http.StatusCreated, `{`, "decode snap response"},
		{"no token", http.StatusCreated, `{}`, "no token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer snap.Close()

			_, err := NewMidtrans(MidtransConfig{ServerKey: "secret-key", SnapURL: snap.URL}).CreateTransaction(t.Context(), Transaction{OrderID: "o1", Amount: 1})
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
			if strings.Contains(err.Error(), "secret-key") {
				t.Fatalf("error leaks the server key: %v", err)
			}
		})
	}
}

func TestMidtransSandbox(t *testing.T) {
	key, url := os.Getenv("TEST_MIDTRANS_SERVER_KEY"), os.Getenv("TEST_MIDTRANS_SNAP_URL")
	if key == "" || url == "" {
		t.Skip("TEST_MIDTRANS_SERVER_KEY and TEST_MIDTRANS_SNAP_URL are not set")
	}
	checkout, err := NewMidtrans(MidtransConfig{ServerKey: key, SnapURL: url}).CreateTransaction(t.Context(), Transaction{
		OrderID: uuid.NewV7(), Amount: 10_000, StartsAt: time.Now(), Duration: 9 * time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if checkout.Token == "" {
		t.Fatal("no token")
	}
}
