package stats

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/platform/metrics"
)

type Drift struct {
	ExpectedStock
	Redis   int
	Missing bool
}

func (d Drift) Diff() int { return d.Redis - d.Available() }

type Reconciler struct {
	repo *Repo
	rdb  *redis.Client
	log  *slog.Logger

	mu   sync.Mutex
	last []Drift
}

func NewReconciler(repo *Repo, rdb *redis.Client, log *slog.Logger) *Reconciler {
	return &Reconciler{repo: repo, rdb: rdb, log: log}
}

func (r *Reconciler) Register(reg *metrics.Registry) {
	reg.GaugeFunc("queuetix_stock_drift",
		"Redis stock minus (quota - sold - pending) in Postgres, from the last reconciliation. Should be 0.",
		[]string{"event", "category"}, r.samples)
}

func (r *Reconciler) Run(ctx context.Context) (more bool, err error) {
	_, err = r.Check(ctx, "")
	return false, err
}

func (r *Reconciler) Check(ctx context.Context, eventID string) ([]Drift, error) {
	expected, err := r.repo.ExpectedStock(ctx, eventID)
	if err != nil {
		return nil, err
	}
	cmds := make([]*redis.StringCmd, len(expected))
	if len(expected) > 0 {
		_, err = r.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
			for i, s := range expected {
				cmds[i] = p.Get(ctx, booking.StockKey(s.EventID, s.CategoryID))
			}
			return nil
		})
		if err != nil && !errors.Is(err, redis.Nil) {
			return nil, fmt.Errorf("read stock: %w", err)
		}
	}

	drifts := make([]Drift, len(expected))
	for i, s := range expected {
		d := Drift{ExpectedStock: s}
		n, err := cmds[i].Int()
		switch {
		case errors.Is(err, redis.Nil):
			d.Missing = true
		case err != nil:
			return nil, fmt.Errorf("read stock of category %s: %w", s.CategoryID, err)
		default:
			d.Redis = n
		}
		drifts[i] = d
		r.report(ctx, d)
	}
	if eventID == "" {
		r.mu.Lock()
		r.last = drifts
		r.mu.Unlock()
	}
	return drifts, nil
}

func (r *Reconciler) report(ctx context.Context, d Drift) {
	attrs := []any{
		"event", d.EventSlug, "category", d.CategoryName, "category_id", d.CategoryID,
		"redis", d.Redis, "quota", d.Quota, "sold", d.Sold, "pending", d.Pending, "drift", d.Diff(),
	}
	switch {
	case d.Missing:
		r.log.ErrorContext(ctx, "stock missing in redis", attrs...)
	case d.Diff() != 0:
		r.log.WarnContext(ctx, "stock drift between redis and postgres", attrs...)
	}
}

func (r *Reconciler) samples(context.Context) ([]metrics.Sample, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	samples := make([]metrics.Sample, len(r.last))
	for i, d := range r.last {
		samples[i] = metrics.Sample{Labels: []string{d.EventSlug, d.CategoryName}, Value: float64(d.Diff())}
	}
	return samples, nil
}
