package stats

import (
	"context"
	"errors"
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

type CategorySales struct {
	ID      string
	Name    string
	Price   int64
	Quota   int
	Sold    int
	Pending int
}

func (r *Repo) EventExists(ctx context.Context, eventID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE id = $1)`, eventID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("find event: %w", err)
	}
	return exists, nil
}

func (r *Repo) CategorySales(ctx context.Context, eventID string) ([]CategorySales, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT c.id::text, c.name, c.price, c.quota, c.sold,
			COALESCE((
				SELECT sum(i.quantity) FROM order_items i JOIN orders o ON o.id = i.order_id
				WHERE i.category_id = c.id AND o.status = 'PENDING'
			), 0)::int
		FROM ticket_categories c
		WHERE c.event_id = $1
		ORDER BY c.created_at, c.id`, eventID)
	if err != nil {
		return nil, fmt.Errorf("select category sales: %w", err)
	}
	sales, err := pgx.CollectRows(rows, pgx.RowToStructByPos[CategorySales])
	if err != nil {
		return nil, fmt.Errorf("scan category sales: %w", err)
	}
	return sales, nil
}

func (r *Repo) EventOrderCounts(ctx context.Context, eventID string) (map[string]int, error) {
	rows, err := r.pool.Query(ctx, `SELECT status, count(*)::int FROM orders WHERE event_id = $1 GROUP BY status`, eventID)
	if err != nil {
		return nil, fmt.Errorf("count event orders: %w", err)
	}
	counts := map[string]int{}
	var status string
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&status, &n}, func() error { counts[status] = n; return nil }); err != nil {
		return nil, fmt.Errorf("scan event orders: %w", err)
	}
	return counts, nil
}

func (r *Repo) FindEvent(ctx context.Context, ref string) (id, slug string, err error) {
	err = r.pool.QueryRow(ctx, `SELECT id::text, slug FROM events WHERE slug = $1 OR id::text = $1`, ref).Scan(&id, &slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", errEventNotFound
	}
	if err != nil {
		return "", "", fmt.Errorf("find event: %w", err)
	}
	return id, slug, nil
}
