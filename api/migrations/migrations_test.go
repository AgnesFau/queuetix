package migrations

import (
	"context"
	"errors"
	"slices"
	"testing"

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
	uniqueViolation = "23505"
	checkViolation  = "23514"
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

			_, err = tx.Exec(ctx, tt.sql)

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
