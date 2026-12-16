package jobqueue

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/scripts/lua"
)

const (
	TicketEmails = "ticket-emails"

	seenTTL     = 7 * 24 * time.Hour
	lease       = 2 * time.Minute
	maxAttempts = 10
	firstDelay  = 30 * time.Second
	maxDelay    = 30 * time.Minute
)

type Queue struct {
	rdb  *redis.Client
	name string
}

func New(rdb *redis.Client, name string) *Queue {
	return &Queue{rdb: rdb, name: name}
}

func (q *Queue) pendingKey() string { return "jobs:" + q.name }

func (q *Queue) leasedKey() string { return "jobs:" + q.name + ":leased" }

func (q *Queue) attemptsKey() string { return "jobs:" + q.name + ":attempts" }

func (q *Queue) deadKey() string { return "jobs:" + q.name + ":dead" }

func (q *Queue) seenKey(id string) string { return "jobs:" + q.name + ":seen:" + id }

func (q *Queue) Enqueue(ctx context.Context, id string) error {
	keys := []string{q.pendingKey(), q.seenKey(id)}
	if err := lua.Enqueue.Run(ctx, q.rdb, keys, id, int(seenTTL.Seconds())).Err(); err != nil {
		return fmt.Errorf("enqueue %s job: %w", q.name, err)
	}
	return nil
}

func (q *Queue) Process(ctx context.Context, handle func(ctx context.Context, id string) error) (more bool, err error) {
	id, attempt, err := q.claim(ctx, time.Now())
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim %s job: %w", q.name, err)
	}

	failure := handle(ctx, id)
	ctx = context.WithoutCancel(ctx)
	if failure == nil {
		return true, q.finish(ctx, id, false)
	}
	failure = fmt.Errorf("%s job %s, attempt %d: %w", q.name, id, attempt, failure)
	if attempt >= maxAttempts {
		return false, errors.Join(fmt.Errorf("giving up: %w", failure), q.finish(ctx, id, true))
	}
	return false, errors.Join(failure, q.retryAt(ctx, id, time.Now().Add(retryDelay(attempt))))
}

func (q *Queue) claim(ctx context.Context, now time.Time) (id string, attempt int, err error) {
	keys := []string{q.pendingKey(), q.leasedKey(), q.attemptsKey()}
	result, err := lua.Claim.Run(ctx, q.rdb, keys, now.UnixMilli(), now.Add(lease).UnixMilli()).Slice()
	if err != nil {
		return "", 0, err
	}
	id, _ = result[0].(string)
	n, _ := result[1].(int64)
	return id, int(n), nil
}

func (q *Queue) finish(ctx context.Context, id string, dead bool) error {
	_, err := q.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.ZRem(ctx, q.leasedKey(), id)
		p.HDel(ctx, q.attemptsKey(), id)
		if dead {
			p.LPush(ctx, q.deadKey(), id)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("finish %s job: %w", q.name, err)
	}
	return nil
}

func (q *Queue) retryAt(ctx context.Context, id string, at time.Time) error {
	if err := q.rdb.ZAddXX(ctx, q.leasedKey(), redis.Z{Score: float64(at.UnixMilli()), Member: id}).Err(); err != nil {
		return fmt.Errorf("retry %s job: %w", q.name, err)
	}
	return nil
}

func retryDelay(attempt int) time.Duration {
	delay := firstDelay
	for range attempt - 1 {
		delay = min(2*delay, maxDelay)
	}
	return delay
}
