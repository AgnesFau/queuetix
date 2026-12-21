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
