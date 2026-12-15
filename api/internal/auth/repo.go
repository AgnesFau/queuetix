package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

const uniqueViolation = "23505"

var (
	errDuplicateUser = errors.New("user already exists")
	errUserNotFound  = errors.New("user not found")
	errUserChanged   = errors.New("user credentials changed")
	errTokenRejected = errors.New("refresh token rejected")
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
	if isUniqueViolation(err) {
		return User{}, errDuplicateUser
	}
	if err != nil {
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	return user, nil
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

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolation
}
