package ticket

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errNotFound = errors.New("not found")

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

type purchase struct {
	OrderID    string
	Email      string
	Name       string
	EventID    string
	EventName  string
	EventVenue string
	StartsAt   time.Time
	Tickets    []purchasedTicket
}

type purchasedTicket struct {
	ID       string
	Code     string
	Category string
}

func (r *Repo) purchase(ctx context.Context, orderID string) (purchase, error) {
	var p purchase
	err := r.pool.QueryRow(ctx,
		`SELECT o.id::text, u.email, u.name, e.id::text, e.name, e.venue, e.starts_at
		FROM orders o JOIN users u ON u.id = o.user_id JOIN events e ON e.id = o.event_id WHERE o.id = $1`, orderID).
		Scan(&p.OrderID, &p.Email, &p.Name, &p.EventID, &p.EventName, &p.EventVenue, &p.StartsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return purchase{}, errNotFound
	}
	if err != nil {
		return purchase{}, fmt.Errorf("select purchase: %w", err)
	}
	rows, err := r.pool.Query(ctx,
		`SELECT t.id::text, t.code, c.name FROM tickets t JOIN ticket_categories c ON c.id = t.category_id
		WHERE t.order_id = $1 ORDER BY c.price DESC, c.id, t.id`, orderID)
	if err != nil {
		return purchase{}, fmt.Errorf("select purchased tickets: %w", err)
	}
	p.Tickets, err = pgx.CollectRows(rows, pgx.RowToStructByPos[purchasedTicket])
	if err != nil {
		return purchase{}, fmt.Errorf("scan purchased tickets: %w", err)
	}
	return p, nil
}
