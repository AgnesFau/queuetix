package jobqueue

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/scripts/lua"
)

const (
	TicketEmails = "ticket-emails"

	seenTTL = 7 * 24 * time.Hour
)

type Queue struct {
	rdb  *redis.Client
	name string
}

func New(rdb *redis.Client, name string) *Queue {
	return &Queue{rdb: rdb, name: name}
}

func (q *Queue) pendingKey() string { return "jobs:" + q.name }

func (q *Queue) seenKey(id string) string { return "jobs:" + q.name + ":seen:" + id }

func (q *Queue) Enqueue(ctx context.Context, id string) error {
	keys := []string{q.pendingKey(), q.seenKey(id)}
	if err := lua.Enqueue.Run(ctx, q.rdb, keys, id, int(seenTTL.Seconds())).Err(); err != nil {
		return fmt.Errorf("enqueue %s job: %w", q.name, err)
	}
	return nil
}
