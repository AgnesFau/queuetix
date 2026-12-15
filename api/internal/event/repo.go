package event

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgnesFau/queuetix/api/internal/platform/database"
)

var errSlugTaken = errors.New("slug already used")

const eventColumns = `id::text, slug, name, venue, starts_at, sale_opens_at, sale_closes_at, admission_rate, status, created_at`

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) CreateEvent(ctx context.Context, e Event) (Event, error) {
	created, err := scanEvent(r.pool.QueryRow(ctx,
		`INSERT INTO events (slug, name, venue, starts_at, sale_opens_at, sale_closes_at, admission_rate)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+eventColumns,
		e.Slug, e.Name, e.Venue, e.StartsAt, e.SaleOpensAt, e.SaleClosesAt, e.AdmissionRate))
	if database.IsUniqueViolation(err) {
		return Event{}, errSlugTaken
	}
	if err != nil {
		return Event{}, fmt.Errorf("insert event: %w", err)
	}
	return created, nil
}

func scanEvent(row pgx.Row) (Event, error) {
	var e Event
	err := row.Scan(&e.ID, &e.Slug, &e.Name, &e.Venue, &e.StartsAt, &e.SaleOpensAt, &e.SaleClosesAt,
		&e.AdmissionRate, &e.Status, &e.CreatedAt)
	return e, err
}
