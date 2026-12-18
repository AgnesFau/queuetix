package queue

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/event"
	"github.com/AgnesFau/queuetix/api/scripts/lua"
)

const (
	maxBacklog = 1500 * time.Millisecond
	clockTTL   = time.Minute
)

type Sales interface {
	OpenSales(ctx context.Context, now time.Time) ([]event.Event, error)
}

type Admitter struct {
	sales Sales
	rdb   *redis.Client
}

func NewAdmitter(sales Sales, rdb *redis.Client) *Admitter {
	return &Admitter{sales: sales, rdb: rdb}
}

func clockKey(eventID string) string {
	return "admission_clock:" + eventID
}

func (a *Admitter) Run(ctx context.Context) (more bool, err error) {
	return false, a.Admit(ctx, time.Now())
}

func (a *Admitter) Admit(ctx context.Context, now time.Time) error {
	events, err := a.sales.OpenSales(ctx, now)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range events {
		if err := a.admitEvent(ctx, e, now); err != nil {
			errs = append(errs, fmt.Errorf("admit buyers of event %s: %w", e.ID, err))
		}
	}
	return errors.Join(errs...)
}

func (a *Admitter) admitEvent(ctx context.Context, e event.Event, now time.Time) error {
	waiting, err := a.rdb.ZCard(ctx, queueKey(e.ID)).Result()
	if err != nil {
		return err
	}
	most := int64(e.AdmissionRate) * maxBacklog.Milliseconds() / 1000
	args := []any{e.ID, now.UnixMilli(), e.AdmissionRate, AdmissionTTL.Milliseconds(), maxBacklog.Milliseconds(), clockTTL.Milliseconds()}
	for range min(waiting, most) {
		args = append(args, rand.Text())
	}
	keys := []string{queueKey(e.ID), clockKey(e.ID), stateKey(e.ID), booking.ActiveHoldsKey(e.ID)}
	for _, c := range e.Categories {
		keys = append(keys, booking.StockKey(e.ID, c.ID))
	}
	return lua.Admit.Run(ctx, a.rdb, keys, args...).Err()
}
