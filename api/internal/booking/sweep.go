package booking

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

const sweepBatch = 100

func (s *Service) SweepHolds(ctx context.Context) (more bool, err error) {
	ids, err := s.stock.ExpiredHolds(ctx, time.Now(), sweepBatch)
	if err != nil {
		return false, err
	}
	var errs []error
	for _, id := range ids {
		if err := s.sweepHold(ctx, id); err != nil {
			errs = append(errs, fmt.Errorf("sweep hold %s: %w", id, err))
		}
	}
	return len(ids) == sweepBatch && len(errs) == 0, errors.Join(errs...)
}

func (s *Service) sweepHold(ctx context.Context, id string) error {
	if uuid.Valid(id) {
		_, err := s.finish(ctx, id, StatusExpired)
		if !errors.Is(err, errOrderNotFound) {
			return err
		}
	}
	_, err := s.stock.Release(ctx, id)
	return err
}
