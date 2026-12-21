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

type Ticket struct {
	ID           string
	OrderID      string
	Code         string
	Status       string
	CategoryName string
	EventID      string
	EventSlug    string
	EventName    string
	EventVenue   string
	StartsAt     time.Time
}

func (r *Repo) ticketsOf(ctx context.Context, userID string) ([]Ticket, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT t.id::text, t.order_id::text, t.code, t.status, c.name, e.id::text, e.slug, e.name, e.venue, e.starts_at
		FROM tickets t JOIN ticket_categories c ON c.id = t.category_id JOIN events e ON e.id = c.event_id
		WHERE t.user_id = $1 ORDER BY e.starts_at, e.id, c.price DESC, c.id, t.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("select tickets: %w", err)
	}
	tickets, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Ticket])
	if err != nil {
		return nil, fmt.Errorf("scan tickets: %w", err)
	}
	return tickets, nil
}

func (r *Repo) eventOfTicket(ctx context.Context, userID, ticketID string) (string, error) {
	var eventID string
	err := r.pool.QueryRow(ctx,
		`SELECT c.event_id::text FROM tickets t JOIN ticket_categories c ON c.id = t.category_id
		WHERE t.id = $1 AND t.user_id = $2`, ticketID, userID).Scan(&eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNotFound
	}
	if err != nil {
		return "", fmt.Errorf("select ticket event: %w", err)
	}
	return eventID, nil
}

type Admission struct {
	TicketID     string
	Code         string
	CategoryName string
	EventName    string
	HolderName   string
}

var errAlreadyUsed = errors.New("ticket already used")

func (r *Repo) markUsed(ctx context.Context, ticketID, eventID string) (Admission, error) {
	var a Admission
	err := r.pool.QueryRow(ctx,
		`UPDATE tickets t SET status = 'USED'
		FROM ticket_categories c, events e, users u
		WHERE t.id = $1 AND t.status = 'VALID'
		  AND c.id = t.category_id AND c.event_id = $2 AND e.id = c.event_id AND u.id = t.user_id
		RETURNING t.id::text, t.code, c.name, e.name, u.name`, ticketID, eventID).
		Scan(&a.TicketID, &a.Code, &a.CategoryName, &a.EventName, &a.HolderName)
	if err == nil {
		return a, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Admission{}, fmt.Errorf("mark ticket used: %w", err)
	}
	var status string
	err = r.pool.QueryRow(ctx,
		`SELECT t.status FROM tickets t JOIN ticket_categories c ON c.id = t.category_id
		WHERE t.id = $1 AND c.event_id = $2`, ticketID, eventID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return Admission{}, errNotFound
	}
	if err != nil {
		return Admission{}, fmt.Errorf("select ticket status: %w", err)
	}
	return Admission{}, errAlreadyUsed
}
