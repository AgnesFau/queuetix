package payment

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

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
