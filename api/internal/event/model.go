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
}
