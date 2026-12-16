package payment

import (
	"context"
	"errors"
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
	Paid        bool   `json:"paid"`
}

type Notification struct {
	OrderID       string
	TransactionID string
	Status        string
	Amount        int64
	Outcome       Outcome
}

type Outcome int

const (
	OutcomeNone Outcome = iota
	OutcomePaid
	OutcomeFailed
)

var (
	ErrInvalidSignature    = errors.New("invalid notification signature")
	ErrInvalidNotification = errors.New("invalid notification")
)

type PaymentProvider interface {
	Name() string
	CreateTransaction(ctx context.Context, t Transaction) (Checkout, error)
	ParseNotification(body []byte) (Notification, error)
}
