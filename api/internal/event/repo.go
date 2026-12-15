package event

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgnesFau/queuetix/api/internal/platform/database"
)

var (
	errSlugTaken = errors.New("slug already used")
	errNotFound  = errors.New("not found")
)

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

func (r *Repo) UpdateEvent(ctx context.Context, id string, change func(e *Event) error) (Event, error) {
	var updated Event
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		e, err := lockEvent(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := change(&e); err != nil {
			return err
		}
		updated, err = scanEvent(tx.QueryRow(ctx,
			`UPDATE events SET name = $2, venue = $3, starts_at = $4, sale_opens_at = $5, sale_closes_at = $6, admission_rate = $7
			WHERE id = $1 RETURNING `+eventColumns,
			e.ID, e.Name, e.Venue, e.StartsAt, e.SaleOpensAt, e.SaleClosesAt, e.AdmissionRate))
		if err != nil {
			return fmt.Errorf("update event: %w", err)
		}
		return nil
	})
	return updated, err
}

func lockEvent(ctx context.Context, tx pgx.Tx, id string) (Event, error) {
	e, err := scanEvent(tx.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE id = $1 FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, errNotFound
	}
	if err != nil {
		return Event{}, fmt.Errorf("lock event: %w", err)
	}
	return e, nil
}

func scanEvent(row pgx.Row) (Event, error) {
	var e Event
	err := row.Scan(&e.ID, &e.Slug, &e.Name, &e.Venue, &e.StartsAt, &e.SaleOpensAt, &e.SaleClosesAt,
		&e.AdmissionRate, &e.Status, &e.CreatedAt)
	return e, err
}
