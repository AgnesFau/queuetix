package testshop

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/event"
	"github.com/AgnesFau/queuetix/api/internal/platform/testdb"
	"github.com/AgnesFau/queuetix/api/internal/platform/testredis"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

type Shop struct {
	T        *testing.T
	Pool     *pgxpool.Pool
	Redis    *redis.Client
	Stock    *booking.Stock
	Events   *event.Service
	Event    event.Event
	Category event.Category
}

func New(t *testing.T, price int64, quota int) *Shop {
	t.Helper()
	s := &Shop{T: t, Pool: testdb.New(t), Redis: testredis.New(t)}
	s.Stock = booking.NewStock(s.Redis)
	s.Events = event.NewService(event.NewRepo(s.Pool), s.Stock)

	ctx, now := t.Context(), time.Now()
	e, createErr := s.Events.Create(ctx, event.CreateInput{
		Name: "Konser", Venue: "GBK", SaleOpensAt: now.Add(-time.Hour), SaleClosesAt: now.Add(time.Hour), StartsAt: now.Add(2 * time.Hour),
	})
	category, categoryErr := s.Events.CreateCategory(ctx, e.ID, event.CategoryInput{Name: "VIP", Price: &price, Quota: quota})
	e, publishErr := s.Events.Publish(ctx, e.ID)
	if err := errors.Join(createErr, categoryErr, publishErr); err != nil {
		t.Fatal(err)
	}
	s.Event, s.Category = e, category
	return s
}

func (s *Shop) User() string {
	s.T.Helper()
	return Value[string](s, `INSERT INTO users (email, name) VALUES (uuidv7() || '@x.test', 'Ayu') RETURNING id::text`)
}

func (s *Shop) Order(orders *booking.Service, user string, quantity int) booking.Order {
	s.T.Helper()
	o, err := orders.Create(s.T.Context(), user, uuid.NewV7(), booking.CreateInput{
		EventID: s.Event.ID, Items: []booking.ItemInput{{CategoryID: s.Category.ID, Quantity: quantity}},
	})
	if err != nil {
		s.T.Fatal(err)
	}
	return o
}

func (s *Shop) Exec(sql string, args ...any) {
	s.T.Helper()
	if _, err := s.Pool.Exec(context.Background(), sql, args...); err != nil {
		s.T.Fatal(err)
	}
}

func (s *Shop) Status(orderID string) string {
	s.T.Helper()
	return Value[string](s, `SELECT status FROM orders WHERE id = $1`, orderID)
}

func (s *Shop) WantStock(want int) {
	s.T.Helper()
	got, err := s.Redis.Get(context.Background(), "stock:"+s.Event.ID+":"+s.Category.ID).Int()
	if err != nil || got != want {
		s.T.Errorf("stock = %d (%v), want %d", got, err, want)
	}
}

func Value[T any](s *Shop, sql string, args ...any) T {
	s.T.Helper()
	var v T
	if err := s.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		s.T.Fatal(err)
	}
	return v
}
