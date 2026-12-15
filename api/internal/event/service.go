package event

import (
	"context"
	"errors"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
)

const (
	maxNameLen           = 150
	defaultAdmissionRate = 200
	maxAdmissionRate     = 10_000
	slugAttempts         = 5
)

type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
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
