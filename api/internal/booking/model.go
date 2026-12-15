package booking

import "time"

const (
	StatusPending   = "PENDING"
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

type Item struct {
	CategoryID string
	Quantity   int
	UnitPrice  int64
}
