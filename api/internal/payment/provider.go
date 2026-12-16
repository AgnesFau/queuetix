package payment

import (
	"context"
	"time"
)

type Transaction struct {
	OrderID   string
	Amount    int64
	StartsAt  time.Time
	Duration  time.Duration
	FinishURL string
}

type Checkout struct {
	Token       string `json:"token"`
	RedirectURL string `json:"redirect_url"`
	ScriptURL   string `json:"script_url"`
	ClientKey   string `json:"client_key"`
}

type PaymentProvider interface {
	Name() string
	CreateTransaction(ctx context.Context, t Transaction) (Checkout, error)
}
