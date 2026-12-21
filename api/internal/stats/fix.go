package stats

import (
	"context"
	"fmt"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/booking"
)

type Fixer struct {
	reconciler *Reconciler
	stock      *booking.Stock
	settle     func(ctx context.Context) error
}

func NewFixer(reconciler *Reconciler, stock *booking.Stock, settle func(ctx context.Context) error) *Fixer {
	return &Fixer{reconciler: reconciler, stock: stock, settle: settle}
}

func Wait(d time.Duration) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
			return nil
		}
	}
}

type FixResult struct {
	Fixed   []Drift
	Skipped []Drift
}

func (f *Fixer) Fix(ctx context.Context, eventRef string) (FixResult, error) {
	eventID, _, err := f.reconciler.repo.FindEvent(ctx, eventRef)
	if err != nil {
		return FixResult{}, err
	}
	first, err := f.reconciler.Check(ctx, eventID)
	if err != nil {
		return FixResult{}, err
	}
	if err := f.settle(ctx); err != nil {
		return FixResult{}, err
	}
	second, err := f.reconciler.Check(ctx, eventID)
	if err != nil {
		return FixResult{}, err
	}

	before := map[string]Drift{}
	for _, d := range first {
		before[d.CategoryID] = d
	}
	var result FixResult
	var changes []booking.Resync
	for _, d := range second {
		if !d.Missing && d.Diff() == 0 {
			continue
		}
		prev, ok := before[d.CategoryID]
		if !ok || prev.Missing != d.Missing || prev.Diff() != d.Diff() {
			result.Skipped = append(result.Skipped, d)
			continue
		}
		change := booking.Resync{CategoryID: d.CategoryID, To: max(0, d.Available())}
		if !d.Missing {
			from := d.Redis
			change.From = &from
		}
		changes = append(changes, change)
		result.Fixed = append(result.Fixed, d)
	}
	if err := f.stock.Resync(ctx, eventID, changes); err != nil {
		return FixResult{Skipped: append(result.Skipped, result.Fixed...)}, fmt.Errorf("fix stock: %w", err)
	}
	return result, nil
}
