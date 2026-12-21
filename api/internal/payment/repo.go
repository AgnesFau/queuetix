package payment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrOrderNotFound = errors.New("order not found")

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) SaveNotification(ctx context.Context, orderID, provider string, n Notification, payload []byte) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO payments (order_id, provider, provider_txn_id, transaction_status, raw_payload)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT ON CONSTRAINT payments_txn_status DO NOTHING`,
		orderID, provider, n.TransactionID, n.Status, json.RawMessage(payload))
	if err != nil {
		return fmt.Errorf("insert payment: %w", err)
	}
	return nil
}

func (r *Repo) OrderAmount(ctx context.Context, orderID string) (int64, error) {
	var amount int64
	err := r.pool.QueryRow(ctx, `SELECT total_amount FROM orders WHERE id::text = $1`, orderID).Scan(&amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrOrderNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("find order amount: %w", err)
	}
	return amount, nil
}
