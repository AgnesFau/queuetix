package queue

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/event"
	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

const (
	StateWaitingOpen = "waiting_open"
	StateWaiting     = "waiting"
)

var errNotInQueue = apierr.New(http.StatusNotFound, "not_in_queue", "join the queue first")

type Status struct {
	State         string
	Position      int
	EstimatedWait time.Duration
	RetryAfter    time.Duration
}

func (s *Service) Status(ctx context.Context, eventID, userID string, now time.Time) (Status, error) {
	e, err := s.events.Schedule(ctx, eventID)
	if err != nil {
		return Status{}, err
	}
	if e.SaleClosed(now) {
		return Status{}, event.ErrSaleClosed
	}
	rank, err := s.rdb.ZRank(ctx, queueKey(e.ID), userID).Result()
	if errors.Is(err, redis.Nil) {
		return Status{}, errNotInQueue
	}
	if err != nil {
		return Status{}, fmt.Errorf("read queue position: %w", err)
	}
	if now.Before(e.SaleOpensAt) {
		return Status{State: StateWaitingOpen, RetryAfter: retryBeforeOpening(e.SaleOpensAt.Sub(now))}, nil
	}
	position := int(rank) + 1
	return Status{
		State:         StateWaiting,
		Position:      position,
		EstimatedWait: estimatedWait(position, e.AdmissionRate),
		RetryAfter:    retryInQueue(position, e.AdmissionRate),
	}, nil
}

func estimatedWait(position, rate int) time.Duration {
	return time.Duration((position+rate-1)/rate) * time.Second
}
