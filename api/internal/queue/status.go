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
	StateAdmitted    = "admitted"
	StatePaused      = "paused"
	StateSoldOut     = "sold_out"
)

var errNotInQueue = apierr.New(http.StatusNotFound, "not_in_queue", "join the queue first")

type Status struct {
	State         string
	Token         string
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
	var admitted, queueState *redis.StringCmd
	var rank *redis.IntCmd
	_, err = s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		admitted = p.Get(ctx, admittedKey(e.ID, userID))
		queueState = p.Get(ctx, StateKey(e.ID))
		rank = p.ZRank(ctx, QueueKey(e.ID), userID)
		return nil
	})
	if err != nil && !errors.Is(err, redis.Nil) {
		return Status{}, fmt.Errorf("read queue status: %w", err)
	}
	if queueState.Val() == queueSoldOut {
		return Status{State: StateSoldOut}, nil
	}
	if admitted.Err() == nil {
		return Status{State: StateAdmitted, Token: admitted.Val()}, nil
	}
	if rank.Err() != nil {
		return Status{}, errNotInQueue
	}
	if now.Before(e.SaleOpensAt) {
		return Status{State: StateWaitingOpen, RetryAfter: retryBeforeOpening(e.SaleOpensAt.Sub(now))}, nil
	}
	position := int(rank.Val()) + 1
	if queueState.Val() == queuePaused {
		return Status{State: StatePaused, Position: position, RetryAfter: retryInQueue(position, e.AdmissionRate)}, nil
	}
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
