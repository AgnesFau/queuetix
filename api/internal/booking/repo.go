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

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.UserID, &o.EventID, &o.Status, &o.TotalAmount, &o.ExpiresAt, &o.IdempotencyKey, &o.CreatedAt)
	return o, err
}
