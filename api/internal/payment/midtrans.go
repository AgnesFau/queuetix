package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	midtransTimeout     = 10 * time.Second
	maxMidtransResponse = 64 << 10
	midtransTimeLayout  = "2006-01-02 15:04:05 -0700"
)

var jakarta = time.FixedZone("WIB", 7*60*60)

type MidtransConfig struct {
	ServerKey string
	ClientKey string
	SnapURL   string
}

type Midtrans struct {
	cfg    MidtransConfig
	client *http.Client
}

func NewMidtrans(cfg MidtransConfig) *Midtrans {
	cfg.SnapURL = strings.TrimRight(cfg.SnapURL, "/")
	return &Midtrans{cfg: cfg, client: &http.Client{Timeout: midtransTimeout}}
}

func (m *Midtrans) Name() string { return "midtrans" }

type snapRequest struct {
	TransactionDetails snapDetails    `json:"transaction_details"`
	Expiry             snapExpiry     `json:"expiry"`
	Callbacks          *snapCallbacks `json:"callbacks,omitempty"`
}

type snapDetails struct {
	OrderID     string `json:"order_id"`
	GrossAmount int64  `json:"gross_amount"`
}

type snapExpiry struct {
	StartTime string `json:"start_time"`
	Unit      string `json:"unit"`
	Duration  int    `json:"duration"`
}

type snapCallbacks struct {
	Finish string `json:"finish"`
}

func (m *Midtrans) CreateTransaction(ctx context.Context, t Transaction) (Checkout, error) {
	in := snapRequest{
		TransactionDetails: snapDetails{OrderID: t.OrderID, GrossAmount: t.Amount},
		Expiry: snapExpiry{
			StartTime: t.StartsAt.In(jakarta).Format(midtransTimeLayout),
			Unit:      "minute",
			Duration:  int(t.Duration / time.Minute),
		},
	}
	if t.FinishURL != "" {
		in.Callbacks = &snapCallbacks{Finish: t.FinishURL}
	}
	body, err := json.Marshal(in)
	if err != nil {
		return Checkout{}, fmt.Errorf("encode snap request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.cfg.SnapURL+"/snap/v1/transactions", bytes.NewReader(body))
	if err != nil {
		return Checkout{}, fmt.Errorf("build snap request: %w", err)
	}
	req.SetBasicAuth(m.cfg.ServerKey, "")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	res, err := m.client.Do(req)
	if err != nil {
		return Checkout{}, fmt.Errorf("create snap transaction: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	var out struct {
		Token         string   `json:"token"`
		RedirectURL   string   `json:"redirect_url"`
		ErrorMessages []string `json:"error_messages"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(res.Body, maxMidtransResponse)).Decode(&out)
	if res.StatusCode != http.StatusCreated {
		return Checkout{}, fmt.Errorf("create snap transaction: status %d: %s", res.StatusCode, strings.Join(out.ErrorMessages, "; "))
	}
	if decodeErr != nil {
		return Checkout{}, fmt.Errorf("decode snap response: %w", decodeErr)
	}
	if out.Token == "" || out.RedirectURL == "" {
		return Checkout{}, errors.New("snap response has no token")
	}
	return Checkout{
		Token:       out.Token,
		RedirectURL: out.RedirectURL,
		ScriptURL:   m.cfg.SnapURL + "/snap/snap.js",
		ClientKey:   m.cfg.ClientKey,
	}, nil
}
