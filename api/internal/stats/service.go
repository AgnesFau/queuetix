package stats

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
	"github.com/AgnesFau/queuetix/api/internal/queue"
)

var errEventNotFound = apierr.New(http.StatusNotFound, "event_not_found", "event not found")

type CategoryStats struct {
	CategorySales
	Available *int
}

type EventStats struct {
	EventID     string
	Categories  []CategoryStats
	Orders      map[string]int
	QueueLength int64
	QueueState  string
	HoldsActive int
	At          time.Time
}

type Service struct {
	repo *Repo
	rdb  *redis.Client
}

func NewService(repo *Repo, rdb *redis.Client) *Service {
	return &Service{repo: repo, rdb: rdb}
}

func (s *Service) EventStats(ctx context.Context, eventID string) (EventStats, error) {
	if !uuid.Valid(eventID) {
		return EventStats{}, errEventNotFound
	}
	exists, err := s.repo.EventExists(ctx, eventID)
	if err != nil {
		return EventStats{}, err
	}
	if !exists {
		return EventStats{}, errEventNotFound
	}
	sales, err := s.repo.CategorySales(ctx, eventID)
	if err != nil {
		return EventStats{}, err
	}
	orders, err := s.repo.EventOrderCounts(ctx, eventID)
	if err != nil {
		return EventStats{}, err
	}
	for _, status := range orderStatuses {
		orders[status] += 0
	}

	stock := make([]*redis.StringCmd, len(sales))
	var queueLength *redis.IntCmd
	var state, holds *redis.StringCmd
	_, err = s.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		for i, c := range sales {
			stock[i] = p.Get(ctx, booking.StockKey(eventID, c.ID))
		}
		queueLength = p.ZCard(ctx, queue.QueueKey(eventID))
		state = p.Get(ctx, queue.StateKey(eventID))
		holds = p.Get(ctx, booking.ActiveHoldsKey(eventID))
		return nil
	})
	if err != nil && !errors.Is(err, redis.Nil) {
		return EventStats{}, fmt.Errorf("read live stats: %w", err)
	}

	out := EventStats{
		EventID: eventID, Orders: orders, QueueLength: queueLength.Val(), QueueState: state.Val(), At: time.Now(),
	}
	if out.QueueState == "" {
		out.QueueState = queueOpen
	}
	out.HoldsActive, _ = holds.Int()
	for i, c := range sales {
		cs := CategoryStats{CategorySales: c}
		if n, err := stock[i].Int(); err == nil {
			cs.Available = &n
		}
		out.Categories = append(out.Categories, cs)
	}
	return out, nil
}
