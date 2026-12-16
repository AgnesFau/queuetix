package payment

import (
	"context"
	"errors"
	"fmt"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

func (s *Service) HandleNotification(ctx context.Context, body []byte) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), notificationTimeout)
	defer cancel()

	if s.provider == nil {
		return errUnavailable
	}
	n, err := s.provider.ParseNotification(body)
	switch {
	case errors.Is(err, ErrInvalidSignature):
		return errInvalidSignature
	case errors.Is(err, ErrInvalidNotification):
		return fmt.Errorf("%w: %w", apierr.Invalid("the notification is not valid"), err)
	case err != nil:
		return err
	}
	order, err := s.orders.Find(ctx, n.OrderID)
	if err != nil {
		return err
	}
	if n.Amount != order.TotalAmount {
		return errAmountMismatch
	}
	if err := s.repo.SaveNotification(ctx, order.ID, s.provider.Name(), n, body); err != nil {
		return err
	}
	switch n.Outcome {
	case OutcomePaid:
		_, err = s.orders.Settle(ctx, order.ID)
	case OutcomeFailed:
		_, err = s.orders.Fail(ctx, order.ID)
	}
	return err
}
