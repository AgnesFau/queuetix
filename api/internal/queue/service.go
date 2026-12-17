package queue

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/event"
	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

const PreQueueWindow = 15 * time.Minute

var errQueueNotOpen = apierr.New(http.StatusForbidden, "queue_not_open", "the queue opens 15 minutes before the sale")

type Events interface {
	Schedule(ctx context.Context, id string) (event.Event, error)
}

type Service struct {
	events Events
	rdb    *redis.Client
}

func NewService(events Events, rdb *redis.Client) *Service {
	return &Service{events: newScheduleCache(events), rdb: rdb}
}

func queueKey(eventID string) string {
	return "queue:" + eventID
}

func (s *Service) Join(ctx context.Context, eventID, userID string, now time.Time) error {
	e, err := s.events.Schedule(ctx, eventID)
	if err != nil {
		return err
	}
	if now.Before(e.SaleOpensAt.Add(-PreQueueWindow)) {
		return errQueueNotOpen
	}
	if e.SaleClosed(now) {
		return event.ErrSaleClosed
	}
	entry := redis.Z{Score: score(now, e.SaleOpensAt, rand.Float64()), Member: userID}
	if err := s.rdb.ZAddNX(ctx, queueKey(e.ID), entry).Err(); err != nil {
		return fmt.Errorf("join queue: %w", err)
	}
	return nil
}

func score(now, opensAt time.Time, random float64) float64 {
	if now.Before(opensAt) {
		return random
	}
	return float64(now.UnixMilli()) + random
}
