package event

import (
	"context"
	"errors"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
)

const (
	maxCategoryNameLen = 60
	maxPrice           = 1_000_000_000
	maxQuota           = 1_000_000
)

type CategoryInput struct {
	Name  string `json:"name"`
	Price *int64 `json:"price"`
	Quota int    `json:"quota"`
}

func (s *Service) CreateCategory(ctx context.Context, eventID string, in CategoryInput) (Category, error) {
	if in.Price == nil {
		return Category{}, apierr.Invalid("price is required")
	}
	c := Category{EventID: eventID, Name: in.Name, Price: *in.Price, Quota: in.Quota}
	if err := c.normalize(); err != nil {
		return Category{}, err
	}
	created, err := s.repo.CreateCategory(ctx, c, func(e Event) error {
		if e.Status != StatusDraft {
			return errEventPublished
		}
		return nil
	})
	if errors.Is(err, errNotFound) {
		return Category{}, errEventNotFound
	}
	return created, err
}

func (c *Category) normalize() error {
	var ok bool
	if c.Name, ok = request.CleanText(c.Name, maxCategoryNameLen); !ok {
		return apierr.Invalid("name must be 1 to 60 characters")
	}
	if c.Price < 0 || c.Price > maxPrice {
		return apierr.Invalid("price must be between 0 and 1000000000")
	}
	if c.Quota < 1 || c.Quota > maxQuota {
		return apierr.Invalid("quota must be between 1 and 1000000")
	}
	return nil
}
