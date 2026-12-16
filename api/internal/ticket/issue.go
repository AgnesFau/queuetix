package ticket

import (
	"context"
	"crypto/rand"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const codeLength = 12

type Issuer struct{}

type soldItem struct {
	CategoryID string
	Quantity   int
}

func (Issuer) Issue(ctx context.Context, tx pgx.Tx, orderID string) error {
	var userID string
	if err := tx.QueryRow(ctx, `SELECT user_id::text FROM orders WHERE id = $1`, orderID).Scan(&userID); err != nil {
		return fmt.Errorf("select ticket owner: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT category_id::text, quantity FROM order_items WHERE order_id = $1 ORDER BY category_id`, orderID)
	if err != nil {
		return fmt.Errorf("select sold items: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[soldItem])
	if err != nil {
		return fmt.Errorf("scan sold items: %w", err)
	}

	var tickets [][]any
	for _, item := range items {
		for range item.Quantity {
			tickets = append(tickets, []any{orderID, item.CategoryID, userID, newCode()})
		}
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"tickets"}, []string{"order_id", "category_id", "user_id", "code"}, pgx.CopyFromRows(tickets))
	if err != nil {
		return fmt.Errorf("insert tickets: %w", err)
	}
	for _, item := range items {
		if _, err := tx.Exec(ctx, `UPDATE ticket_categories SET sold = sold + $2 WHERE id = $1`, item.CategoryID, item.Quantity); err != nil {
			return fmt.Errorf("count sold tickets: %w", err)
		}
	}
	return nil
}

func newCode() string {
	return "QT-" + rand.Text()[:codeLength]
}
