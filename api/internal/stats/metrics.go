package stats

import (
	"context"
	"errors"
	"fmt"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/metrics"
	"github.com/AgnesFau/queuetix/api/internal/queue"
)

const queueOpen = "OPEN"

var orderStatuses = []string{"PENDING", "PAID", "EXPIRED", "FAILED", "CANCELLED", "PAID_LATE"}

type Collector struct {
	repo *Repo
	rdb  *redis.Client
}

func NewCollector(repo *Repo, rdb *redis.Client) *Collector {
	return &Collector{repo: repo, rdb: rdb}
}

func (c *Collector) Register(reg *metrics.Registry) {
	reg.GaugeFunc("queuetix_queue_length", "Buyers waiting in the queue of each published event.", []string{"event"}, c.queueLength)
	reg.GaugeFunc("queuetix_queue_state", "Queue state of each published event (1 for the current state).", []string{"event", "state"}, c.queueState)
	reg.GaugeFunc("queuetix_stock_remaining", "Live stock in Redis by event and category.", []string{"event", "category"}, c.stock)
	reg.GaugeFunc("queuetix_holds_active", "Holds waiting for payment by event.", []string{"event"}, c.holds)
	reg.GaugeFunc("queuetix_orders", "Orders by event and status.", []string{"event", "status"}, c.orders)
}

type eventRef struct{ id, slug string }

func (c *Collector) events(ctx context.Context) ([]Category, []eventRef, error) {
	categories, err := c.repo.PublishedCategories(ctx)
	if err != nil {
		return nil, nil, err
	}
	var events []eventRef
	for _, cat := range categories {
		if len(events) == 0 || events[len(events)-1].id != cat.EventID {
			events = append(events, eventRef{cat.EventID, cat.EventSlug})
		}
	}
	return categories, events, nil
}

func (c *Collector) perEvent(ctx context.Context, cmd func(p redis.Pipeliner, eventID string) redis.Cmder, value func(cmd redis.Cmder, e eventRef) []metrics.Sample) ([]metrics.Sample, error) {
	_, events, err := c.events(ctx)
	if err != nil || len(events) == 0 {
		return nil, err
	}
	cmds := make([]redis.Cmder, len(events))
	_, err = c.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		for i, e := range events {
			cmds[i] = cmd(p, e.id)
		}
		return nil
	})
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, fmt.Errorf("read redis: %w", err)
	}
	var samples []metrics.Sample
	for i, e := range events {
		samples = append(samples, value(cmds[i], e)...)
	}
	return samples, nil
}

func (c *Collector) queueLength(ctx context.Context) ([]metrics.Sample, error) {
	return c.perEvent(ctx,
		func(p redis.Pipeliner, id string) redis.Cmder { return p.ZCard(ctx, queue.QueueKey(id)) },
		func(cmd redis.Cmder, e eventRef) []metrics.Sample {
			return []metrics.Sample{{Labels: []string{e.slug}, Value: float64(cmd.(*redis.IntCmd).Val())}}
		})
}

func (c *Collector) queueState(ctx context.Context) ([]metrics.Sample, error) {
	return c.perEvent(ctx,
		func(p redis.Pipeliner, id string) redis.Cmder { return p.Get(ctx, queue.StateKey(id)) },
		func(cmd redis.Cmder, e eventRef) []metrics.Sample {
			current := cmd.(*redis.StringCmd).Val()
			if current == "" {
				current = queueOpen
			}
			var samples []metrics.Sample
			for _, s := range []string{queueOpen, "PAUSED", "SOLD_OUT"} {
				v := 0.0
				if s == current {
					v = 1
				}
				samples = append(samples, metrics.Sample{Labels: []string{e.slug, s}, Value: v})
			}
			return samples
		})
}

func (c *Collector) holds(ctx context.Context) ([]metrics.Sample, error) {
	return c.perEvent(ctx,
		func(p redis.Pipeliner, id string) redis.Cmder { return p.Get(ctx, booking.ActiveHoldsKey(id)) },
		func(cmd redis.Cmder, e eventRef) []metrics.Sample {
			n, _ := cmd.(*redis.StringCmd).Float64()
			return []metrics.Sample{{Labels: []string{e.slug}, Value: n}}
		})
}

func (c *Collector) stock(ctx context.Context) ([]metrics.Sample, error) {
	categories, _, err := c.events(ctx)
	if err != nil || len(categories) == 0 {
		return nil, err
	}
	cmds := make([]*redis.StringCmd, len(categories))
	_, err = c.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		for i, cat := range categories {
			cmds[i] = p.Get(ctx, booking.StockKey(cat.EventID, cat.ID))
		}
		return nil
	})
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, fmt.Errorf("read stock: %w", err)
	}
	var samples []metrics.Sample
	for i, cat := range categories {
		n, err := cmds[i].Float64()
		if err != nil {
			continue
		}
		samples = append(samples, metrics.Sample{Labels: []string{cat.EventSlug, cat.Name}, Value: n})
	}
	return samples, nil
}

func (c *Collector) orders(ctx context.Context) ([]metrics.Sample, error) {
	_, events, err := c.events(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := c.repo.OrderCounts(ctx)
	if err != nil {
		return nil, err
	}
	byKey := map[[2]string]int{}
	for _, oc := range counts {
		byKey[[2]string{oc.EventSlug, oc.Status}] = oc.Count
	}
	var samples []metrics.Sample
	for _, e := range events {
		for _, s := range orderStatuses {
			samples = append(samples, metrics.Sample{Labels: []string{e.slug, s}, Value: float64(byKey[[2]string{e.slug, s}])})
		}
	}
	return samples, nil
}
