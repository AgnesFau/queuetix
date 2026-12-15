package booking

import (
	"context"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/platform/testredis"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

type stockFixture struct {
	t     *testing.T
	rdb   *redis.Client
	stock *Stock
	event string
	catA  string
	catB  string
}

func newStockFixture(t *testing.T, a, b int) *stockFixture {
	t.Helper()
	rdb := testredis.New(t)
	f := &stockFixture{t: t, rdb: rdb, stock: NewStock(rdb), event: uuid.NewV7(), catA: uuid.NewV7(), catB: uuid.NewV7()}
	if err := f.stock.Load(context.Background(), f.event, map[string]int{f.catA: a, f.catB: b}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *stockFixture) wantInt(key string, want int) {
	f.t.Helper()
	got, err := f.rdb.Get(context.Background(), key).Int()
	if err == redis.Nil {
		got, err = 0, nil
	}
	if err != nil {
		f.t.Fatal(err)
	}
	if got != want {
		f.t.Errorf("%s = %d, want %d", key, got, want)
	}
}

func TestLoadOverwritesStock(t *testing.T) {
	f := newStockFixture(t, 5, 7)
	if err := f.stock.Load(context.Background(), f.event, map[string]int{f.catA: 9}); err != nil {
		t.Fatal(err)
	}
	f.wantInt(stockKey(f.event, f.catA), 9)
	f.wantInt(stockKey(f.event, f.catB), 7)
}
