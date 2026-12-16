package migrations

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AgnesFau/queuetix/api/internal/platform/testdb"
)

func TestMigrationsUpDownUp(t *testing.T) {
	pool := testdb.NewEmpty(t)
	up := testdb.MigrationFiles(t, ".up.sql")
	down := testdb.MigrationFiles(t, ".down.sql")
	slices.Reverse(down)

	for _, files := range [][]string{up, down} {
		for _, f := range files {
			testdb.Exec(t, pool, f)
		}
	}

	var tables int
	err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_tables WHERE schemaname = 'public'`).Scan(&tables)
	if err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Fatalf("%d tables left after rolling back everything", tables)
	}

	for _, f := range up {
		testdb.Exec(t, pool, f)
	}
}

const (
	notNullViolation    = "23502"
	foreignKeyViolation = "23503"
	uniqueViolation     = "23505"
	checkViolation      = "23514"
)

type constraintCase struct {
	name     string
	sql      string
	wantCode string
}

func runConstraintCases(t *testing.T, setup string, cases []constraintCase) {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, setup); err != nil {
				t.Fatalf("setup: %v", err)
			}

			_, err = tx.Exec(ctx, tt.sql, pgx.QueryExecModeSimpleProtocol)

			code := ""
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				code = pgErr.Code
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if code != tt.wantCode {
				t.Fatalf("code = %q, want %q (%v)", code, tt.wantCode, err)
			}
		})
	}
}

func TestUsersConstraints(t *testing.T) {
	runConstraintCases(t,
		`INSERT INTO users (email, google_sub, name) VALUES ('a@x.test', 'g1', 'A')`,
		[]constraintCase{
			{"another user", `INSERT INTO users (email, name) VALUES ('b@x.test', 'B')`, ""},
			{"two users without google", `INSERT INTO users (email, name) VALUES ('b@x.test', 'B'), ('c@x.test', 'C')`, ""},
			{"duplicate email", `INSERT INTO users (email, name) VALUES ('a@x.test', 'B')`, uniqueViolation},
			{"duplicate google_sub", `INSERT INTO users (email, google_sub, name) VALUES ('b@x.test', 'g1', 'B')`, uniqueViolation},
			{"uppercase email", `INSERT INTO users (email, name) VALUES ('B@x.test', 'B')`, checkViolation},
			{"unknown role", `INSERT INTO users (email, name, role) VALUES ('b@x.test', 'B', 'root')`, checkViolation},
		})
}

func TestRefreshTokensConstraints(t *testing.T) {
	runConstraintCases(t,
		`INSERT INTO users (id, email, name) VALUES ('00000000-0000-7000-8000-000000000001', 'a@x.test', 'A');
		 INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ('00000000-0000-7000-8000-000000000001', 'h1', now())`,
		[]constraintCase{
			{"second token for a user", `INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ('00000000-0000-7000-8000-000000000001', 'h2', now())`, ""},
			{"duplicate hash", `INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ('00000000-0000-7000-8000-000000000001', 'h1', now())`, uniqueViolation},
			{"unknown user", `INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ('00000000-0000-7000-8000-000000000002', 'h2', now())`, foreignKeyViolation},
			{"missing expiry", `INSERT INTO refresh_tokens (user_id, token_hash) VALUES ('00000000-0000-7000-8000-000000000001', 'h2')`, notNullViolation},
			{"deleting the user removes tokens", `DELETE FROM users`, ""},
		})
}

const insertEvent = `INSERT INTO events (id, slug, name, venue, starts_at, sale_opens_at, sale_closes_at)
	VALUES ('00000000-0000-7000-8000-00000000000e', 'e1', 'E', 'V', now() + interval '3 days', now(), now() + interval '2 days')`

func TestEventsConstraints(t *testing.T) {
	runConstraintCases(t, insertEvent, []constraintCase{
		{"publish", `UPDATE events SET status = 'PUBLISHED'`, ""},
		{"duplicate slug", `INSERT INTO events (slug, name, venue, starts_at, sale_opens_at, sale_closes_at) SELECT slug, name, venue, starts_at, sale_opens_at, sale_closes_at FROM events`, uniqueViolation},
		{"unknown status", `UPDATE events SET status = 'OPEN'`, checkViolation},
		{"zero admission rate", `UPDATE events SET admission_rate = 0`, checkViolation},
		{"sale closes before it opens", `UPDATE events SET sale_closes_at = sale_opens_at`, checkViolation},
		{"sale closes after the show starts", `UPDATE events SET sale_closes_at = starts_at + interval '1 second'`, checkViolation},
	})
}

const insertCategory = insertEvent + `;
	INSERT INTO ticket_categories (id, event_id, name, price, quota, sold)
	VALUES ('00000000-0000-7000-8000-00000000000c', '00000000-0000-7000-8000-00000000000e', 'Festival', 500000, 10, 9)`

func TestTicketCategoriesConstraints(t *testing.T) {
	runConstraintCases(t, insertCategory, []constraintCase{
		{"sell the last ticket", `UPDATE ticket_categories SET sold = sold + 1`, ""},
		{"free ticket", `UPDATE ticket_categories SET price = 0`, ""},
		{"oversell", `UPDATE ticket_categories SET sold = sold + 2`, checkViolation},
		{"quota below sold", `UPDATE ticket_categories SET quota = 8`, checkViolation},
		{"negative sold", `UPDATE ticket_categories SET sold = -1`, checkViolation},
		{"zero quota", `UPDATE ticket_categories SET sold = 0, quota = 0`, checkViolation},
		{"negative price", `UPDATE ticket_categories SET price = -1`, checkViolation},
		{"unknown event", `UPDATE ticket_categories SET event_id = uuidv7()`, foreignKeyViolation},
	})
}

const insertOrder = insertCategory + `;
	INSERT INTO users (id, email, name) VALUES ('00000000-0000-7000-8000-00000000000a', 'a@x.test', 'A');
	INSERT INTO orders (id, user_id, event_id, total_amount, expires_at, idempotency_key)
	VALUES ('00000000-0000-7000-8000-00000000000d', '00000000-0000-7000-8000-00000000000a', '00000000-0000-7000-8000-00000000000e', 500000, now(), 'k1')`

func TestOrdersConstraints(t *testing.T) {
	another := func(key string) string {
		return `INSERT INTO orders (user_id, event_id, total_amount, expires_at, idempotency_key) SELECT user_id, event_id, 1, now(), '` + key + `' FROM orders`
	}
	runConstraintCases(t, insertOrder, []constraintCase{
		{"second pending order for the event", another("k2"), uniqueViolation},
		{"new order after the first was cancelled", `UPDATE orders SET status = 'CANCELLED'; ` + another("k2"), ""},
		{"same idempotency key", `UPDATE orders SET status = 'CANCELLED'; ` + another("k1"), uniqueViolation},
		{"unknown status", `UPDATE orders SET status = 'DONE'`, checkViolation},
		{"negative total", `UPDATE orders SET total_amount = -1`, checkViolation},
		{"empty idempotency key", `UPDATE orders SET idempotency_key = ''`, checkViolation},
		{"unknown event", `UPDATE orders SET event_id = uuidv7()`, foreignKeyViolation},
		{"user with orders cannot be deleted", `DELETE FROM users`, foreignKeyViolation},
	})
}

const insertOrderItem = insertOrder + `;
	INSERT INTO order_items (order_id, category_id, quantity, unit_price)
	VALUES ('00000000-0000-7000-8000-00000000000d', '00000000-0000-7000-8000-00000000000c', 1, 500000)`

func TestOrderItemsConstraints(t *testing.T) {
	runConstraintCases(t, insertOrderItem, []constraintCase{
		{"same category twice", `INSERT INTO order_items (order_id, category_id, quantity, unit_price) SELECT order_id, category_id, 1, 1 FROM order_items`, uniqueViolation},
		{"zero quantity", `UPDATE order_items SET quantity = 0`, checkViolation},
		{"negative price", `UPDATE order_items SET unit_price = -1`, checkViolation},
		{"unknown order", `UPDATE order_items SET order_id = uuidv7()`, foreignKeyViolation},
		{"ordered category cannot be deleted", `DELETE FROM ticket_categories`, foreignKeyViolation},
		{"deleting the order removes its items", `DELETE FROM orders; DELETE FROM ticket_categories`, ""},
	})
}

const insertPayment = insertOrder + `;
	INSERT INTO payments (order_id, provider, provider_txn_id, transaction_status, raw_payload)
	VALUES ('00000000-0000-7000-8000-00000000000d', 'midtrans', 't1', 'pending', '{}')`

func TestPaymentsConstraints(t *testing.T) {
	another := func(txn, status string) string {
		return `INSERT INTO payments (order_id, provider, provider_txn_id, transaction_status, raw_payload)
			SELECT order_id, provider, '` + txn + `', '` + status + `', '{}' FROM payments`
	}
	runConstraintCases(t, insertPayment, []constraintCase{
		{"next status of the transaction", another("t1", "settlement"), ""},
		{"another transaction for the order", another("t2", "pending"), ""},
		{"same transaction and status", another("t1", "pending"), uniqueViolation},
		{"empty transaction id", another("", "pending"), checkViolation},
		{"empty status", another("t2", ""), checkViolation},
		{"unknown order", `UPDATE payments SET order_id = uuidv7()`, foreignKeyViolation},
		{"order with payments cannot be deleted", `DELETE FROM orders`, foreignKeyViolation},
	})
}

const insertTicket = insertOrder + `;
	INSERT INTO tickets (order_id, category_id, user_id, code)
	VALUES ('00000000-0000-7000-8000-00000000000d', '00000000-0000-7000-8000-00000000000c', '00000000-0000-7000-8000-00000000000a', 'C1')`

func TestTicketsConstraints(t *testing.T) {
	another := func(code string) string {
		return `INSERT INTO tickets (order_id, category_id, user_id, code) SELECT order_id, category_id, user_id, '` + code + `' FROM tickets`
	}
	runConstraintCases(t, insertTicket, []constraintCase{
		{"second ticket for the order", another("C2"), ""},
		{"use the ticket", `UPDATE tickets SET status = 'USED'`, ""},
		{"duplicate code", another("C1"), uniqueViolation},
		{"empty code", another(""), checkViolation},
		{"unknown status", `UPDATE tickets SET status = 'LOST'`, checkViolation},
		{"unknown category", `UPDATE tickets SET category_id = uuidv7()`, foreignKeyViolation},
		{"unknown user", `UPDATE tickets SET user_id = uuidv7()`, foreignKeyViolation},
		{"order with tickets cannot be deleted", `DELETE FROM orders`, foreignKeyViolation},
	})
}
