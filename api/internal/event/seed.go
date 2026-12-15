package event

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type demoEvent struct {
	name       string
	venue      string
	opensIn    time.Duration
	categories []CategoryInput
}

func demoEvents() []demoEvent {
	price := func(p int64) *int64 { return &p }
	return []demoEvent{
		{"Senja di Istora", "Istora Senayan, Jakarta", 0, []CategoryInput{
			{Name: "Festival", Price: price(450_000), Quota: 500},
			{Name: "Tribun", Price: price(300_000), Quota: 300},
		}},
		{"Nada Nusantara Fest", "Lapangan D Senayan, Jakarta", time.Hour, []CategoryInput{
			{Name: "VIP", Price: price(1_500_000), Quota: 100},
			{Name: "Festival", Price: price(750_000), Quota: 1_000},
		}},
		{"Malam Akustik Bandung", "Sabuga ITB, Bandung", 7 * 24 * time.Hour, []CategoryInput{
			{Name: "Reguler", Price: price(200_000), Quota: 800},
		}},
	}
}

func (s *Service) SeedDemo(ctx context.Context, now time.Time) ([]Event, error) {
	now = now.Truncate(time.Minute)
	var seeded []Event
	for _, demo := range demoEvents() {
		e, err := s.seedOne(ctx, demo, now)
		if err != nil {
			return nil, fmt.Errorf("seed %q: %w", demo.name, err)
		}
		seeded = append(seeded, e)
	}
	return seeded, nil
}

func (s *Service) seedOne(ctx context.Context, demo demoEvent, now time.Time) (Event, error) {
	e, err := s.repo.EventBySlug(ctx, slugify(demo.name))
	if errors.Is(err, errNotFound) {
		opens := now.Add(demo.opensIn)
		e, err = s.Create(ctx, CreateInput{
			Name:         demo.name,
			Venue:        demo.venue,
			SaleOpensAt:  opens,
			SaleClosesAt: opens.Add(30 * 24 * time.Hour),
			StartsAt:     opens.Add(45 * 24 * time.Hour),
		})
	}
	if err != nil {
		return Event{}, err
	}
	if e.Status != StatusDraft {
		return e, nil
	}
	for _, c := range demo.categories[len(e.Categories):] {
		if _, err := s.CreateCategory(ctx, e.ID, c); err != nil {
			return Event{}, err
		}
	}
	return s.Publish(ctx, e.ID)
}
