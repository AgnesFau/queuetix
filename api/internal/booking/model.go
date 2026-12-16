package booking

import "time"

const (
	StatusPending   = "PENDING"
	StatusPaid      = "PAID"
	StatusFailed    = "FAILED"
	StatusCancelled = "CANCELLED"
)

type Order struct {
	ID             string
	UserID         string
	EventID        string
	Status         string
	TotalAmount    int64
	ExpiresAt      time.Time
	IdempotencyKey string
	CreatedAt      time.Time
	Items          []Item
}

type Detail struct {
	Order
	EventSlug  string
	EventName  string
	EventVenue string
	StartsAt   time.Time
	Items      []DetailItem
}

type DetailItem struct {
	Item
	CategoryName string
}

type Item struct {
	CategoryID string
	Quantity   int
	UnitPrice  int64
}
