package payment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

const (
	payWindow  = 9 * time.Minute
	payTimeout = 15 * time.Second
	payLockTTL = 20 * time.Second

	notificationTimeout = 15 * time.Second
)

var (
	errOrderNotPayable  = apierr.New(http.StatusConflict, "order_not_payable", "only a pending order can be paid")
	errOrderExpired     = apierr.New(http.StatusConflict, "order_expired", "the time to pay for this order is over")
	errInProgress       = apierr.New(http.StatusConflict, "request_in_progress", "the payment is already being prepared")
	errUnavailable      = apierr.New(http.StatusServiceUnavailable, "payment_unavailable", "the payment service is not available")
	errInvalidSignature = apierr.New(http.StatusUnauthorized, "invalid_signature", "the signature is not valid")
	errAmountMismatch   = apierr.New(http.StatusUnauthorized, "amount_mismatch", "the amount does not match the order")
	errTryAgain         = apierr.New(http.StatusServiceUnavailable, apierr.CodeUnavailable, "try again later")
)

type Service struct {
	repo      *Repo
	orders    *booking.Service
	rdb       *redis.Client
	provider  PaymentProvider
	publicURL string
}

func NewService(repo *Repo, orders *booking.Service, rdb *redis.Client, provider PaymentProvider, publicURL string) *Service {
	return &Service{repo: repo, orders: orders, rdb: rdb, provider: provider, publicURL: strings.TrimRight(publicURL, "/")}
}

func checkoutKey(orderID string) string { return "checkout:" + orderID }

func (s *Service) Pay(ctx context.Context, userID, orderID string) (Checkout, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), payTimeout)
	defer cancel()

	order, err := s.orders.Get(ctx, userID, orderID)
	if err != nil {
		return Checkout{}, err
	}
	if order.Status != booking.StatusPending {
		return Checkout{}, errOrderNotPayable
	}
	start := order.ExpiresAt.Add(-booking.HoldDuration)
	remaining := time.Until(start.Add(payWindow))
	if remaining <= 0 {
		return Checkout{}, errOrderExpired
	}
	if order.TotalAmount == 0 {
		return s.payFree(ctx, order.ID)
	}
	if s.provider == nil {
		return Checkout{}, errUnavailable
	}

	lock := checkoutKey(order.ID) + ":lock"
	locked, err := s.rdb.SetNX(ctx, lock, "1", payLockTTL).Result()
	if err != nil {
		return Checkout{}, fmt.Errorf("lock checkout: %w", err)
	}
	if !locked {
		return Checkout{}, errInProgress
	}
	defer s.unlock(ctx, lock)

	checkout, ok, err := s.savedCheckout(ctx, order.ID)
	if err != nil || ok {
		return checkout, err
	}
	checkout, err = s.provider.CreateTransaction(ctx, Transaction{
		OrderID: order.ID, Amount: order.TotalAmount, StartsAt: start, Duration: payWindow,
		FinishURL: s.publicURL + "/orders/" + order.ID + "/result",
	})
	if err != nil {
		return Checkout{}, fmt.Errorf("%w: %w", errUnavailable, err)
	}
	if err := s.saveCheckout(ctx, order.ID, checkout, remaining); err != nil {
		slog.WarnContext(ctx, "checkout not saved", "order_id", order.ID, "err", err)
	}
	return checkout, nil
}

func (s *Service) payFree(ctx context.Context, orderID string) (Checkout, error) {
	status, err := s.orders.Settle(ctx, orderID)
	if err != nil {
		return Checkout{}, err
	}
	if status != booking.StatusPaid {
		return Checkout{}, errOrderNotPayable
	}
	return Checkout{Paid: true}, nil
}

func (s *Service) unlock(ctx context.Context, lock string) {
	if err := s.rdb.Del(context.WithoutCancel(ctx), lock).Err(); err != nil {
		slog.WarnContext(ctx, "checkout not unlocked", "err", err)
	}
}

func (s *Service) savedCheckout(ctx context.Context, orderID string) (Checkout, bool, error) {
	raw, err := s.rdb.Get(ctx, checkoutKey(orderID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return Checkout{}, false, nil
	}
	if err != nil {
		return Checkout{}, false, fmt.Errorf("get checkout: %w", err)
	}
	var c Checkout
	if err := json.Unmarshal(raw, &c); err != nil {
		return Checkout{}, false, fmt.Errorf("decode checkout: %w", err)
	}
	return c, true, nil
}

func (s *Service) saveCheckout(ctx context.Context, orderID string, c Checkout, ttl time.Duration) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("encode checkout: %w", err)
	}
	if err := s.rdb.Set(ctx, checkoutKey(orderID), raw, ttl).Err(); err != nil {
		return fmt.Errorf("set checkout: %w", err)
	}
	return nil
}
