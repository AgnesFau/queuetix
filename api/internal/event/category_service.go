package event

import (
	"context"
	"errors"
	"net/http"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
)

const (
	maxCategoryNameLen = 60
	maxPrice           = 1_000_000_000
	maxQuota           = 1_000_000
)

var (
	errCategoryNotFound  = apierr.New(http.StatusNotFound, "category_not_found", "ticket category not found")
	errCategoryHasOrders = apierr.New(http.StatusConflict, "category_has_orders", "a category with orders cannot be deleted")
	errLastCategory      = apierr.New(http.StatusConflict, "last_category", "a published event needs at least one category")
	errQuotaBelowSold    = apierr.New(http.StatusConflict, "quota_below_sold", "quota cannot be lower than the tickets already sold")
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

type UpdateCategoryInput struct {
	Name  *string `json:"name"`
	Price *int64  `json:"price"`
	Quota *int    `json:"quota"`
}

func (s *Service) UpdateCategory(ctx context.Context, id string, in UpdateCategoryInput) (Category, error) {
	updated, err := s.repo.UpdateCategory(ctx, id, func(e Event, c *Category) error {
		before := *c
		set(&c.Name, in.Name)
		set(&c.Price, in.Price)
		set(&c.Quota, in.Quota)
		if err := c.normalize(); err != nil {
			return err
		}
		if e.Status != StatusDraft && c.Price != before.Price {
			return errEventPublished
		}
		if c.Quota < c.Sold {
			return errQuotaBelowSold
		}
		return nil
	})
	if errors.Is(err, errNotFound) {
		return Category{}, errCategoryNotFound
	}
	return updated, err
}

func (s *Service) DeleteCategory(ctx context.Context, id string) error {
	err := s.repo.DeleteCategory(ctx, id, func(e Event, remaining int) error {
		if e.Status != StatusDraft && remaining == 0 {
			return errLastCategory
		}
		return nil
	})
	switch {
	case errors.Is(err, errNotFound):
		return errCategoryNotFound
	case errors.Is(err, errInUse):
		return errCategoryHasOrders
	}
	return err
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
