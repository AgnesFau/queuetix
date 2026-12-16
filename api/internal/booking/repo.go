package booking

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgnesFau/queuetix/api/internal/platform/database"
)

var (
	errNotFound       = errors.New("not found")
	errDuplicateKey   = errors.New("idempotency key already used")
	errAlreadyPending = errors.New("user already has a pending order")
	errCommitUnknown  = errors.New("commit outcome unknown")
)

const orderColumns = `id::text, user_id::text, event_id::text, status, total_amount, expires_at, idempotency_key, created_at`

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) Prices(ctx context.Context, eventID string) (map[string]int64, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text, price FROM ticket_categories WHERE event_id = $1`, eventID)
	if err != nil {
		return nil, fmt.Errorf("select prices: %w", err)
	}
	prices := make(map[string]int64)
	var id string
	var price int64
	_, err = pgx.ForEachRow(rows, []any{&id, &price}, func() error {
		prices[id] = price
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan prices: %w", err)
	}
	return prices, nil
}

func (r *Repo) CreateOrder(ctx context.Context, o Order) (Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin order: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	created, err := scanOrder(tx.QueryRow(ctx,
		`INSERT INTO orders (id, user_id, event_id, total_amount, expires_at, idempotency_key)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+orderColumns,
		o.ID, o.UserID, o.EventID, o.TotalAmount, o.ExpiresAt, o.IdempotencyKey))
	if database.IsUniqueViolation(err) {
		switch database.Constraint(err) {
		case "orders_user_idempotency_key":
			return Order{}, errDuplicateKey
		case "orders_one_pending_per_event":
			return Order{}, errAlreadyPending
		}
	}
	if err != nil {
		return Order{}, fmt.Errorf("insert order: %w", err)
	}

	_, err = tx.CopyFrom(ctx, pgx.Identifier{"order_items"}, []string{"order_id", "category_id", "quantity", "unit_price"},
		pgx.CopyFromSlice(len(o.Items), func(i int) ([]any, error) {
			item := o.Items[i]
			return []any{o.ID, item.CategoryID, item.Quantity, item.UnitPrice}, nil
		}))
	if err != nil {
		return Order{}, fmt.Errorf("insert order items: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) || errors.Is(err, pgx.ErrTxCommitRollback) {
			return Order{}, fmt.Errorf("commit order: %w", err)
		}
		return Order{}, fmt.Errorf("%w: %w", errCommitUnknown, err)
	}
	created.Items = o.Items
	return created, nil
}

func (r *Repo) OrderByKey(ctx context.Context, userID, key string) (Order, error) {
	return r.order(ctx, `SELECT `+orderColumns+` FROM orders WHERE user_id = $1 AND idempotency_key = $2`, userID, key)
}

func (r *Repo) OrderByID(ctx context.Context, id string) (Order, error) {
	return r.order(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = $1`, id)
}

func (r *Repo) order(ctx context.Context, sql string, args ...any) (Order, error) {
	o, err := scanOrder(r.pool.QueryRow(ctx, sql, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, errNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("select order: %w", err)
	}
	rows, err := r.pool.Query(ctx, `SELECT category_id::text, quantity, unit_price FROM order_items WHERE order_id = $1 ORDER BY unit_price DESC, category_id`, o.ID)
	if err != nil {
		return Order{}, fmt.Errorf("select order items: %w", err)
	}
	o.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Item])
	if err != nil {
		return Order{}, fmt.Errorf("scan order items: %w", err)
	}
	return o, nil
}

func (r *Repo) OrderDetail(ctx context.Context, userID, id string) (Detail, error) {
	details, err := r.details(ctx, `o.user_id = $1 AND o.id = $2`, userID, id)
	if err != nil {
		return Detail{}, err
	}
	if len(details) == 0 {
		return Detail{}, errNotFound
	}
	return details[0], nil
}

func (r *Repo) CancelOrder(ctx context.Context, userID, id string) (string, error) {
	status, _, err := r.transition(ctx, StatusCancelled, nil, `user_id = $1 AND id = $2`, userID, id)
	return status, err
}

func (r *Repo) FinishOrder(ctx context.Context, id, status string, onPaid func(pgx.Tx) error) (final string, changed bool, err error) {
	return r.transition(ctx, status, onPaid, `id = $1`, id)
}

func (r *Repo) transition(ctx context.Context, to string, onPaid func(pgx.Tx) error, where string, args ...any) (status string, changed bool, err error) {
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var id string
		err := tx.QueryRow(ctx, `SELECT id::text, status FROM orders WHERE `+where+` FOR UPDATE`, args...).Scan(&id, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return fmt.Errorf("lock order: %w", err)
		}
		if to = nextStatus(status, to); to == status {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE orders SET status = $2, paid_at = CASE WHEN $3 THEN now() END WHERE id = $1`, id, to, to == StatusPaid || to == StatusPaidLate)
		if err != nil {
			return fmt.Errorf("update order status: %w", err)
		}
		if to == StatusPaid {
			if err := onPaid(tx); err != nil {
				return err
			}
		}
		status, changed = to, true
		return nil
	})
	return status, changed && err == nil, err
}

func nextStatus(current, to string) string {
	switch {
	case current == StatusPending:
		return to
	case to == StatusPaid && current != StatusPaid:
		return StatusPaidLate
	}
	return current
}

func (r *Repo) OrdersOf(ctx context.Context, userID string, limit int) ([]Detail, error) {
	return r.details(ctx, `o.user_id = $1 ORDER BY o.created_at DESC, o.id DESC LIMIT $2`, userID, limit)
}

func (r *Repo) details(ctx context.Context, where string, args ...any) ([]Detail, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT o.id::text, o.user_id::text, o.event_id::text, o.status, o.total_amount, o.expires_at, o.created_at,
			e.slug, e.name, e.venue, e.starts_at
		FROM orders o JOIN events e ON e.id = o.event_id WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("select order details: %w", err)
	}
	details, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Detail, error) {
		var d Detail
		err := row.Scan(&d.ID, &d.UserID, &d.EventID, &d.Status, &d.TotalAmount, &d.ExpiresAt, &d.CreatedAt,
			&d.EventSlug, &d.EventName, &d.EventVenue, &d.StartsAt)
		return d, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan order details: %w", err)
	}

	index := make(map[string]int, len(details))
	ids := make([]string, len(details))
	for i, d := range details {
		index[d.ID], ids[i] = i, d.ID
	}
	rows, err = r.pool.Query(ctx,
		`SELECT i.order_id::text, i.category_id::text, c.name, i.quantity, i.unit_price
		FROM order_items i JOIN ticket_categories c ON c.id = i.category_id
		WHERE i.order_id = ANY($1::uuid[]) ORDER BY i.unit_price DESC, i.category_id`, ids)
	if err != nil {
		return nil, fmt.Errorf("select order detail items: %w", err)
	}
	var orderID string
	var item DetailItem
	_, err = pgx.ForEachRow(rows, []any{&orderID, &item.CategoryID, &item.CategoryName, &item.Quantity, &item.UnitPrice}, func() error {
		d := &details[index[orderID]]
		d.Items = append(d.Items, item)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan order detail items: %w", err)
	}
	return details, nil
}

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.UserID, &o.EventID, &o.Status, &o.TotalAmount, &o.ExpiresAt, &o.IdempotencyKey, &o.CreatedAt)
	return o, err
}
