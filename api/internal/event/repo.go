package event

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgnesFau/queuetix/api/internal/platform/database"
)

var (
	errSlugTaken = errors.New("slug already used")
	errNotFound  = errors.New("not found")
	errInUse     = errors.New("still referenced")
)

const eventColumns = `id::text, slug, name, venue, starts_at, sale_opens_at, sale_closes_at, admission_rate, status, created_at`

const categoryColumns = `id::text, event_id::text, name, price, quota, sold`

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

func (r *Repo) PublishEvent(ctx context.Context, id string, check func(e Event) error) (Event, error) {
	var published Event
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		e, err := lockEvent(ctx, tx, id)
		if err != nil {
			return err
		}
		categories, err := categoriesOf(ctx, tx, []string{id})
		if err != nil {
			return err
		}
		e.Categories = categories[id]
		if err := check(e); err != nil {
			return err
		}
		published, err = scanEvent(tx.QueryRow(ctx,
			`UPDATE events SET status = 'PUBLISHED' WHERE id = $1 RETURNING `+eventColumns, id))
		if err != nil {
			return fmt.Errorf("publish event: %w", err)
		}
		return nil
	})
	return published, err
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

func (r *Repo) ListEvents(ctx context.Context) ([]Event, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+eventColumns+` FROM events ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("select events: %w", err)
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) { return scanEvent(row) })
	if err != nil {
		return nil, fmt.Errorf("scan events: %w", err)
	}
	return r.withCategories(ctx, events)
}

func (r *Repo) withCategories(ctx context.Context, events []Event) ([]Event, error) {
	ids := make([]string, len(events))
	for i, e := range events {
		ids[i] = e.ID
	}
	categories, err := categoriesOf(ctx, r.pool, ids)
	if err != nil {
		return nil, err
	}
	for i := range events {
		events[i].Categories = categories[events[i].ID]
	}
	return events, nil
}

func (r *Repo) PublishedEvents(ctx context.Context) ([]Event, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+eventColumns+` FROM events WHERE status = 'PUBLISHED' ORDER BY starts_at, id`)
	if err != nil {
		return nil, fmt.Errorf("select published events: %w", err)
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) { return scanEvent(row) })
	if err != nil {
		return nil, fmt.Errorf("scan published events: %w", err)
	}
	return events, nil
}

func (r *Repo) OpenSales(ctx context.Context, now time.Time) ([]Event, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+eventColumns+` FROM events WHERE status = 'PUBLISHED' AND sale_opens_at <= $1 AND sale_closes_at > $1 ORDER BY id`, now)
	if err != nil {
		return nil, fmt.Errorf("select open sales: %w", err)
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) { return scanEvent(row) })
	if err != nil {
		return nil, fmt.Errorf("scan open sales: %w", err)
	}
	return r.withCategories(ctx, events)
}

func (r *Repo) EventBySlug(ctx context.Context, slug string) (Event, error) {
	e, err := scanEvent(r.pool.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE slug = $1`, slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, errNotFound
	}
	if err != nil {
		return Event{}, fmt.Errorf("select event by slug: %w", err)
	}
	categories, err := categoriesOf(ctx, r.pool, []string{e.ID})
	if err != nil {
		return Event{}, err
	}
	e.Categories = categories[e.ID]
	return e, nil
}

func (r *Repo) EventByID(ctx context.Context, id string) (Event, error) {
	e, err := scanEvent(r.pool.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, errNotFound
	}
	if err != nil {
		return Event{}, fmt.Errorf("select event: %w", err)
	}
	return e, nil
}

func (r *Repo) CreateCategory(ctx context.Context, c Category, check func(e Event) error) (Category, error) {
	var created Category
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		e, err := lockEvent(ctx, tx, c.EventID)
		if err != nil {
			return err
		}
		if err := check(e); err != nil {
			return err
		}
		created, err = scanCategory(tx.QueryRow(ctx,
			`INSERT INTO ticket_categories (event_id, name, price, quota) VALUES ($1, $2, $3, $4) RETURNING `+categoryColumns,
			c.EventID, c.Name, c.Price, c.Quota))
		if err != nil {
			return fmt.Errorf("insert category: %w", err)
		}
		return nil
	})
	return created, err
}

func (r *Repo) UpdateCategory(ctx context.Context, id string, change func(e Event, c *Category) error) (Category, error) {
	var updated Category
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		e, c, err := lockCategory(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := change(e, &c); err != nil {
			return err
		}
		updated, err = scanCategory(tx.QueryRow(ctx,
			`UPDATE ticket_categories SET name = $2, price = $3, quota = $4 WHERE id = $1 RETURNING `+categoryColumns,
			c.ID, c.Name, c.Price, c.Quota))
		if err != nil {
			return fmt.Errorf("update category: %w", err)
		}
		return nil
	})
	return updated, err
}

func (r *Repo) DeleteCategory(ctx context.Context, id string, check func(e Event, remaining int) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		e, _, err := lockCategory(ctx, tx, id)
		if err != nil {
			return err
		}
		var remaining int
		err = tx.QueryRow(ctx, `SELECT count(*) FROM ticket_categories WHERE event_id = $1 AND id <> $2`, e.ID, id).Scan(&remaining)
		if err != nil {
			return fmt.Errorf("count categories: %w", err)
		}
		if err := check(e, remaining); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM ticket_categories WHERE id = $1`, id)
		if database.IsForeignKeyViolation(err) {
			return errInUse
		}
		if err != nil {
			return fmt.Errorf("delete category: %w", err)
		}
		return nil
	})
}

func lockCategory(ctx context.Context, tx pgx.Tx, id string) (Event, Category, error) {
	var eventID string
	err := tx.QueryRow(ctx, `SELECT event_id::text FROM ticket_categories WHERE id = $1`, id).Scan(&eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, Category{}, errNotFound
	}
	if err != nil {
		return Event{}, Category{}, fmt.Errorf("select category event: %w", err)
	}
	e, err := lockEvent(ctx, tx, eventID)
	if err != nil {
		return Event{}, Category{}, err
	}
	c, err := scanCategory(tx.QueryRow(ctx, `SELECT `+categoryColumns+` FROM ticket_categories WHERE id = $1 FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, Category{}, errNotFound
	}
	if err != nil {
		return Event{}, Category{}, fmt.Errorf("lock category: %w", err)
	}
	return e, c, nil
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func categoriesOf(ctx context.Context, db querier, eventIDs []string) (map[string][]Category, error) {
	rows, err := db.Query(ctx,
		`SELECT `+categoryColumns+` FROM ticket_categories WHERE event_id = ANY($1::uuid[]) ORDER BY price DESC, created_at, id`, eventIDs)
	if err != nil {
		return nil, fmt.Errorf("select categories: %w", err)
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Category, error) { return scanCategory(row) })
	if err != nil {
		return nil, fmt.Errorf("scan categories: %w", err)
	}
	byEvent := make(map[string][]Category)
	for _, c := range all {
		byEvent[c.EventID] = append(byEvent[c.EventID], c)
	}
	return byEvent, nil
}

func scanCategory(row pgx.Row) (Category, error) {
	var c Category
	err := row.Scan(&c.ID, &c.EventID, &c.Name, &c.Price, &c.Quota, &c.Sold)
	return c, err
}

func scanEvent(row pgx.Row) (Event, error) {
	var e Event
	err := row.Scan(&e.ID, &e.Slug, &e.Name, &e.Venue, &e.StartsAt, &e.SaleOpensAt, &e.SaleClosesAt,
		&e.AdmissionRate, &e.Status, &e.CreatedAt)
	return e, err
}
