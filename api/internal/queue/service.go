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
	"github.com/AgnesFau/queuetix/api/scripts/lua"
)

const (
	PreQueueWindow = 15 * time.Minute

	queuePaused  = "PAUSED"
	queueSoldOut = "SOLD_OUT"
)

var (
	errQueueNotOpen = apierr.New(http.StatusForbidden, "queue_not_open", "the queue opens 15 minutes before the sale")
	errSoldOut      = apierr.New(http.StatusConflict, "event_sold_out", "all tickets are sold")
)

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

func stateKey(eventID string) string {
	return "queue_state:" + eventID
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
	keys := []string{queueKey(e.ID), admittedKey(e.ID, userID), stateKey(e.ID)}
	result, err := lua.Join.Run(ctx, s.rdb, keys, score(now, e.SaleOpensAt, rand.Float64()), userID).Text()
	if err != nil {
		return fmt.Errorf("join queue: %w", err)
	}
	if result == "sold_out" {
		return errSoldOut
	}
	return nil
}

func score(now, opensAt time.Time, random float64) float64 {
	if now.Before(opensAt) {
		return random
	}
	return float64(now.UnixMilli()) + random
}
