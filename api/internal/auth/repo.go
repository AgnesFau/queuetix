package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgnesFau/queuetix/api/internal/platform/database"
)

const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

var (
	errDuplicateUser    = errors.New("user already exists")
	errUserNotFound     = errors.New("user not found")
	errUserChanged      = errors.New("user credentials changed")
	errTokenRejected    = errors.New("refresh token rejected")
	errGoogleUnverified = errors.New("google email is not verified")
	errGoogleConflict   = errors.New("email is linked to another google account")
)

type User struct {
	ID           string
	Email        string
	Name         string
	Role         string
	PasswordHash *string
	GoogleSub    *string
}

const userColumns = `id::text, email, name, role, password_hash, google_sub`

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) CreateUser(ctx context.Context, email, name, passwordHash string) (User, error) {
	user, err := scanUser(r.pool.QueryRow(ctx,
		`INSERT INTO users (email, name, password_hash) VALUES ($1, $2, $3) RETURNING `+userColumns,
		email, name, passwordHash))
	if database.IsUniqueViolation(err) {
		return User{}, errDuplicateUser
	}
	if err != nil {
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	return user, nil
}

func (r *Repo) UpsertAdmin(ctx context.Context, email, name, passwordHash string) (User, error) {
	var user User
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var err error
		user, err = scanUser(tx.QueryRow(ctx,
			`INSERT INTO users (email, name, password_hash, role) VALUES ($1, $2, $3, 'admin')
			ON CONFLICT (email) DO UPDATE
			SET name = EXCLUDED.name, password_hash = EXCLUDED.password_hash, role = 'admin'
			RETURNING `+userColumns,
			email, name, passwordHash))
		if err != nil {
			return fmt.Errorf("upsert admin: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, user.ID); err != nil {
			return fmt.Errorf("revoke sessions: %w", err)
		}
		return nil
	})
	return user, err
}

func (r *Repo) UserByEmail(ctx context.Context, email string) (User, error) {
	user, err := scanUser(r.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email))
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, errUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("select user by email: %w", err)
	}
	return user, nil
}

func (r *Repo) UserByID(ctx context.Context, id string) (User, error) {
	user, err := scanUser(r.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, errUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("select user by id: %w", err)
	}
	return user, nil
}

func (r *Repo) CreatePasswordSession(ctx context.Context, userID, passwordHash, tokenHash string, expiresAt time.Time) error {
	tag, err := r.pool.Exec(ctx,
		`WITH owner AS (
			SELECT id FROM users WHERE id = $1 AND password_hash = $2 FOR SHARE
		)
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		SELECT id, $3, $4 FROM owner`,
		userID, passwordHash, tokenHash, expiresAt)
	if err != nil {
		return fmt.Errorf("insert refresh token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errUserChanged
	}
	return nil
}

func (r *Repo) RotateRefreshToken(ctx context.Context, oldHash, newHash string, expiresAt time.Time) (User, error) {
	var user User
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var err error
		user, err = scanUser(tx.QueryRow(ctx,
			`SELECT `+userColumns+` FROM users
			WHERE id = (SELECT user_id FROM refresh_tokens WHERE token_hash = $1)
			FOR SHARE`, oldHash))
		if errors.Is(err, pgx.ErrNoRows) {
			return errTokenRejected
		}
		if err != nil {
			return fmt.Errorf("lock token owner: %w", err)
		}

		tag, err := tx.Exec(ctx,
			`UPDATE refresh_tokens SET revoked_at = now()
			WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now()`, oldHash)
		if err != nil {
			return fmt.Errorf("revoke refresh token: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return errTokenRejected
		}

		if _, err := tx.Exec(ctx,
			`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
			user.ID, newHash, expiresAt); err != nil {
			return fmt.Errorf("insert refresh token: %w", err)
		}
		return nil
	})
	return user, err
}

func (r *Repo) CreateGoogleSession(ctx context.Context, profile GoogleProfile, tokenHash string, expiresAt time.Time) (User, error) {
	var user User
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var err error
		user, err = findOrLinkGoogleUser(ctx, tx, profile)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
			user.ID, tokenHash, expiresAt); err != nil {
			return fmt.Errorf("insert refresh token: %w", err)
		}
		return nil
	})
	return user, err
}

func findOrLinkGoogleUser(ctx context.Context, tx pgx.Tx, profile GoogleProfile) (User, error) {
	user, err := scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE google_sub = $1`, profile.Sub))
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return User{}, fmt.Errorf("select user by google_sub: %w", err)
	}
	if !profile.EmailVerified {
		return User{}, errGoogleUnverified
	}

	user, err = scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1 FOR UPDATE`, profile.Email))
	if errors.Is(err, pgx.ErrNoRows) {
		user, err = scanUser(tx.QueryRow(ctx,
			`INSERT INTO users (email, name, google_sub) VALUES ($1, $2, $3) RETURNING `+userColumns,
			profile.Email, profile.Name, profile.Sub))
		if database.IsUniqueViolation(err) {
			return User{}, errDuplicateUser
		}
		if err != nil {
			return User{}, fmt.Errorf("insert google user: %w", err)
		}
		return user, nil
	}
	if err != nil {
		return User{}, fmt.Errorf("select user by email: %w", err)
	}
	if user.GoogleSub != nil {
		if *user.GoogleSub != profile.Sub {
			return User{}, errGoogleConflict
		}
		return user, nil
	}

	user, err = scanUser(tx.QueryRow(ctx,
		`UPDATE users SET google_sub = $2, password_hash = NULL WHERE id = $1 RETURNING `+userColumns,
		user.ID, profile.Sub))
	if err != nil {
		return User{}, fmt.Errorf("link google account: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, user.ID); err != nil {
		return User{}, fmt.Errorf("revoke sessions: %w", err)
	}
	return user, nil
}

func (r *Repo) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash)
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.PasswordHash, &u.GoogleSub)
	return u, err
}

func (r *Repo) EnsureUsers(ctx context.Context, emails []string, name string) (map[string]string, error) {
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO users (email, name) SELECT unnest($1::text[]), $2 ON CONFLICT (email) DO NOTHING`,
		emails, name); err != nil {
		return nil, fmt.Errorf("insert users: %w", err)
	}
	rows, err := r.pool.Query(ctx, `SELECT email, id::text, role FROM users WHERE email = ANY($1)`, emails)
	if err != nil {
		return nil, fmt.Errorf("find users: %w", err)
	}
	defer rows.Close()
	ids := make(map[string]string, len(emails))
	for rows.Next() {
		var email, id, role string
		if err := rows.Scan(&email, &id, &role); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		if role != RoleUser {
			return nil, fmt.Errorf("%s already exists as %s", email, role)
		}
		ids[email] = id
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("find users: %w", err)
	}
	return ids, nil
}
