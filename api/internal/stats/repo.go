package stats

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Category struct {
	EventID   string
	EventSlug string
	ID        string
	Name      string
}

type OrderCount struct {
	EventSlug string
	Status    string
	Count     int
}

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) PublishedCategories(ctx context.Context) ([]Category, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT e.id::text, e.slug, c.id::text, c.name
		FROM events e JOIN ticket_categories c ON c.event_id = e.id
		WHERE e.status = 'PUBLISHED'
		ORDER BY e.slug, c.name, c.id`)
	if err != nil {
		return nil, fmt.Errorf("select published categories: %w", err)
	}
	categories, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Category])
	if err != nil {
		return nil, fmt.Errorf("scan published categories: %w", err)
	}
	return categories, nil
}

func (r *Repo) OrderCounts(ctx context.Context) ([]OrderCount, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT e.slug, o.status, count(*)::int
		FROM orders o JOIN events e ON e.id = o.event_id
		WHERE e.status = 'PUBLISHED'
		GROUP BY e.slug, o.status`)
	if err != nil {
		return nil, fmt.Errorf("count orders: %w", err)
	}
	counts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[OrderCount])
	if err != nil {
		return nil, fmt.Errorf("scan order counts: %w", err)
	}
	return counts, nil
}

type ExpectedStock struct {
	EventID      string
	EventSlug    string
	CategoryID   string
	CategoryName string
	Quota        int
	Sold         int
	Pending      int
}

func (s ExpectedStock) Available() int { return s.Quota - s.Sold - s.Pending }

func (r *Repo) ExpectedStock(ctx context.Context, eventID string) ([]ExpectedStock, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT e.id::text, e.slug, c.id::text, c.name, c.quota, c.sold,
			COALESCE((
				SELECT sum(i.quantity) FROM order_items i JOIN orders o ON o.id = i.order_id
				WHERE i.category_id = c.id AND o.status = 'PENDING'
			), 0)::int
		FROM events e JOIN ticket_categories c ON c.event_id = e.id
		WHERE e.status = 'PUBLISHED' AND ($1 = '' OR e.id::text = $1)
		ORDER BY e.slug, c.name, c.id`, eventID)
	if err != nil {
		return nil, fmt.Errorf("select expected stock: %w", err)
	}
	stock, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ExpectedStock])
	if err != nil {
		return nil, fmt.Errorf("scan expected stock: %w", err)
	}
	return stock, nil
}
