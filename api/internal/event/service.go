package event

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

const (
	maxNameLen           = 150
	defaultAdmissionRate = 200
	maxAdmissionRate     = 10_000
	slugAttempts         = 5
)

var (
	errEventNotFound    = apierr.New(http.StatusNotFound, "event_not_found", "event not found")
	errAlreadyPublished = apierr.New(http.StatusConflict, "event_already_published", "event is already published")
	errNoCategories     = apierr.New(http.StatusConflict, "event_has_no_categories", "add at least one ticket category before publishing")
	errSaleNotOpen      = apierr.New(http.StatusForbidden, "sale_not_open", "ticket sales have not opened yet")
	ErrSaleClosed       = apierr.New(http.StatusForbidden, "sale_closed", "ticket sales are closed")
	errEventPublished   = apierr.New(http.StatusConflict, "event_published", "this can no longer be changed after the event is published")
)

type Stock interface {
	Load(ctx context.Context, eventID string, available map[string]int) error
	Adjust(ctx context.Context, eventID, categoryID string, delta int) error
}

type Service struct {
	repo  *Repo
	stock Stock
}

func NewService(repo *Repo, stock Stock) *Service {
	return &Service{repo: repo, stock: stock}
}

type CreateInput struct {
	Name          string    `json:"name"`
	Venue         string    `json:"venue"`
	StartsAt      time.Time `json:"starts_at"`
	SaleOpensAt   time.Time `json:"sale_opens_at"`
	SaleClosesAt  time.Time `json:"sale_closes_at"`
	AdmissionRate *int      `json:"admission_rate"`
}

func (s *Service) Create(ctx context.Context, in CreateInput) (Event, error) {
	e := Event{
		Name:          in.Name,
		Venue:         in.Venue,
		StartsAt:      in.StartsAt,
		SaleOpensAt:   in.SaleOpensAt,
		SaleClosesAt:  in.SaleClosesAt,
		AdmissionRate: defaultAdmissionRate,
	}
	if in.AdmissionRate != nil {
		e.AdmissionRate = *in.AdmissionRate
	}
	if err := e.normalize(); err != nil {
		return Event{}, err
	}

	slug := slugify(e.Name)
	e.Slug = slug
	for range slugAttempts {
		created, err := s.repo.CreateEvent(ctx, e)
		if !errors.Is(err, errSlugTaken) {
			return created, err
		}
		e.Slug = withSuffix(slug)
	}
	return Event{}, errSlugTaken
}

type UpdateInput struct {
	Name          *string    `json:"name"`
	Venue         *string    `json:"venue"`
	StartsAt      *time.Time `json:"starts_at"`
	SaleOpensAt   *time.Time `json:"sale_opens_at"`
	SaleClosesAt  *time.Time `json:"sale_closes_at"`
	AdmissionRate *int       `json:"admission_rate"`
}

func (s *Service) Update(ctx context.Context, id string, in UpdateInput) (Event, error) {
	e, err := s.repo.UpdateEvent(ctx, id, func(e *Event) error {
		before := *e
		set(&e.Name, in.Name)
		set(&e.Venue, in.Venue)
		set(&e.StartsAt, in.StartsAt)
		set(&e.SaleOpensAt, in.SaleOpensAt)
		set(&e.SaleClosesAt, in.SaleClosesAt)
		set(&e.AdmissionRate, in.AdmissionRate)

		datesChanged := !e.StartsAt.Equal(before.StartsAt) || !e.SaleOpensAt.Equal(before.SaleOpensAt) ||
			!e.SaleClosesAt.Equal(before.SaleClosesAt)
		if before.Status != StatusDraft && datesChanged {
			return errEventPublished
		}
		return e.normalize()
	})
	if errors.Is(err, errNotFound) {
		return Event{}, errEventNotFound
	}
	return e, err
}

func (s *Service) List(ctx context.Context) ([]Event, error) {
	return s.repo.ListEvents(ctx)
}

func (s *Service) Publish(ctx context.Context, id string) (Event, error) {
	e, err := s.repo.PublishEvent(ctx, id, func(e Event) error {
		if e.Status != StatusDraft {
			return errAlreadyPublished
		}
		if len(e.Categories) == 0 {
			return errNoCategories
		}
		available := make(map[string]int, len(e.Categories))
		for _, c := range e.Categories {
			available[c.ID] = c.Quota - c.Sold
		}
		return s.stock.Load(ctx, e.ID, available)
	})
	if errors.Is(err, errNotFound) {
		return Event{}, errEventNotFound
	}
	return e, err
}

func (s *Service) Published(ctx context.Context) ([]Event, error) {
	return s.repo.PublishedEvents(ctx)
}

func (s *Service) PublishedBySlug(ctx context.Context, slug string) (Event, error) {
	if !validSlug(slug) {
		return Event{}, errEventNotFound
	}
	e, err := s.repo.EventBySlug(ctx, slug)
	if errors.Is(err, errNotFound) || (err == nil && e.Status != StatusPublished) {
		return Event{}, errEventNotFound
	}
	return e, err
}

func (s *Service) Schedule(ctx context.Context, id string) (Event, error) {
	if !uuid.Valid(id) {
		return Event{}, errEventNotFound
	}
	e, err := s.repo.EventByID(ctx, id)
	if errors.Is(err, errNotFound) || (err == nil && e.Status == StatusDraft) {
		return Event{}, errEventNotFound
	}
	return e, err
}

func (s *Service) OpenSales(ctx context.Context, now time.Time) ([]Event, error) {
	return s.repo.OpenSales(ctx, now)
}

func (s *Service) CheckSaleOpen(ctx context.Context, id string, now time.Time) error {
	e, err := s.Schedule(ctx, id)
	switch {
	case err != nil:
		return err
	case now.Before(e.SaleOpensAt):
		return errSaleNotOpen
	case e.SaleClosed(now):
		return ErrSaleClosed
	}
	return nil
}

func set[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

func (e *Event) normalize() error {
	var ok bool
	if e.Name, ok = request.CleanText(e.Name, maxNameLen); !ok {
		return apierr.Invalid("name must be 1 to 150 characters")
	}
	if e.Venue, ok = request.CleanText(e.Venue, maxNameLen); !ok {
		return apierr.Invalid("venue must be 1 to 150 characters")
	}
	if e.StartsAt.IsZero() || e.SaleOpensAt.IsZero() || e.SaleClosesAt.IsZero() {
		return apierr.Invalid("starts_at, sale_opens_at and sale_closes_at are required")
	}
	if !e.SaleOpensAt.Before(e.SaleClosesAt) {
		return apierr.Invalid("sale_opens_at must be before sale_closes_at")
	}
	if e.SaleClosesAt.After(e.StartsAt) {
		return apierr.Invalid("sale_closes_at must not be after starts_at")
	}
	if e.AdmissionRate < 1 || e.AdmissionRate > maxAdmissionRate {
		return apierr.Invalid("admission_rate must be between 1 and 10000")
	}
	return nil
}
