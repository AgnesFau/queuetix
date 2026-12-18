package event

import "time"

const (
	StatusDraft     = "DRAFT"
	StatusPublished = "PUBLISHED"
)

type Event struct {
	ID            string
	Slug          string
	Name          string
	Venue         string
	StartsAt      time.Time
	SaleOpensAt   time.Time
	SaleClosesAt  time.Time
	AdmissionRate int
	Status        string
	CreatedAt     time.Time
	Categories    []Category
}

func (e Event) SaleClosed(now time.Time) bool {
	return e.Status != StatusPublished || !now.Before(e.SaleClosesAt)
}

type Category struct {
	ID      string
	EventID string
	Name    string
	Price   int64
	Quota   int
	Sold    int
}
