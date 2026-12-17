package booking

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
	f.wantInt(StockKey(f.event, f.catA), 9)
	f.wantInt(StockKey(f.event, f.catB), 7)
}

func (f *stockFixture) hold(user string, a, b int) (string, error) {
	f.t.Helper()
	h := Hold{OrderID: uuid.NewV7(), EventID: f.event, UserID: user, Items: map[string]int{}, ExpiresAt: time.Now().Add(10 * time.Minute)}
	if a > 0 {
		h.Items[f.catA] = a
	}
	if b > 0 {
		h.Items[f.catB] = b
	}
	return h.OrderID, f.stock.Hold(context.Background(), h)
}

func (f *stockFixture) wantState(user string, a, b, active, bought int, pending string) {
	f.t.Helper()
	f.wantInt(StockKey(f.event, f.catA), a)
	f.wantInt(StockKey(f.event, f.catB), b)
	f.wantInt(ActiveHoldsKey(f.event), active)
	f.wantInt(boughtKey(f.event, user), bought)
	if got := f.rdb.Get(context.Background(), pendingKey(f.event, user)).Val(); got != pending {
		f.t.Errorf("pending = %q, want %q", got, pending)
	}
}

func TestHoldSucceeds(t *testing.T) {
	f := newStockFixture(t, 5, 7)
	user := uuid.NewV7()

	order, err := f.hold(user, 1, 3)
	if err != nil {
		t.Fatal(err)
	}

	f.wantState(user, 4, 4, 1, 4, order)
	record := f.rdb.HGetAll(context.Background(), holdKey(order)).Val()
	if record["event"] != f.event || record["user"] != user || record["item:"+f.catA] != "1" || record["item:"+f.catB] != "3" {
		t.Fatalf("hold record = %v", record)
	}
	score, err := f.rdb.ZScore(context.Background(), expiryKey, order).Result()
	if err != nil || strconv.FormatInt(int64(score), 10) != record["expires_at"] {
		t.Fatalf("expiry score = %v (%v), record = %v", score, err, record)
	}
}

func TestHoldIsSafeToRetry(t *testing.T) {
	f := newStockFixture(t, 5, 5)
	h := Hold{OrderID: uuid.NewV7(), EventID: f.event, UserID: uuid.NewV7(), Items: map[string]int{f.catA: 2}, ExpiresAt: time.Now()}
	for range 2 {
		if err := f.stock.Hold(context.Background(), h); err != nil {
			t.Fatal(err)
		}
	}
	f.wantState(h.UserID, 3, 5, 1, 2, h.OrderID)
}

func TestHoldRejectedChangesNothing(t *testing.T) {
	tests := []struct {
		name    string
		a, b    int
		prepare func(f *stockFixture, user string)
		want    error
		bought  int
	}{
		{"one category is sold out", 1, 3, nil, ErrSoldOut, 0},
		{"more than four tickets", 3, 2, nil, ErrTicketLimit, 0},
		{"limit counts earlier purchases", 2, 0, func(f *stockFixture, user string) {
			f.rdb.Set(context.Background(), boughtKey(f.event, user), 3, 0)
		}, ErrTicketLimit, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newStockFixture(t, 5, 2)
			user := uuid.NewV7()
			if tt.prepare != nil {
				tt.prepare(f, user)
			}
			order, err := f.hold(user, tt.a, tt.b)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			f.wantState(user, 5, 2, 0, tt.bought, "")
			if f.rdb.Exists(context.Background(), holdKey(order)).Val() != 0 {
				t.Fatal("rejected hold left a record")
			}
		})
	}
}

func TestHoldRejectsSecondPendingOrder(t *testing.T) {
	f := newStockFixture(t, 5, 5)
	user := uuid.NewV7()
	order, err := f.hold(user, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.hold(user, 1, 0); !errors.Is(err, ErrOrderPending) {
		t.Fatalf("err = %v, want ErrOrderPending", err)
	}
	f.wantState(user, 4, 5, 1, 1, order)
	if _, err := f.hold(uuid.NewV7(), 1, 0); err != nil {
		t.Fatalf("another user: %v", err)
	}
}

func TestHoldFailsWhenStockWasNeverLoaded(t *testing.T) {
	f := newStockFixture(t, 5, 5)
	f.event = uuid.NewV7()
	_, err := f.hold(uuid.NewV7(), 1, 0)
	if err == nil || errors.Is(err, ErrSoldOut) {
		t.Fatalf("err = %v, want an internal error", err)
	}
}

func TestHoldRejectsInvalidQuantity(t *testing.T) {
	f := newStockFixture(t, 5, 5)
	for _, items := range []map[string]int{nil, {f.catA: 0}, {f.catA: -1}} {
		err := f.stock.Hold(context.Background(), Hold{OrderID: uuid.NewV7(), EventID: f.event, UserID: uuid.NewV7(), Items: items})
		if err == nil {
			t.Errorf("items %v accepted", items)
		}
	}
	f.wantInt(StockKey(f.event, f.catA), 5)
}

func (f *stockFixture) wantNoHold(order string) {
	f.t.Helper()
	ctx := context.Background()
	if f.rdb.Exists(ctx, holdKey(order)).Val() != 0 {
		f.t.Error("hold record still exists")
	}
	if err := f.rdb.ZScore(ctx, expiryKey, order).Err(); err != redis.Nil {
		f.t.Errorf("order is still in %s (%v)", expiryKey, err)
	}
}

func TestReleaseRestoresStockOnce(t *testing.T) {
	f := newStockFixture(t, 5, 7)
	user := uuid.NewV7()
	order, err := f.hold(user, 1, 3)
	if err != nil {
		t.Fatal(err)
	}

	for i, want := range []bool{true, false} {
		released, err := f.stock.Release(context.Background(), order)
		if err != nil || released != want {
			t.Fatalf("release %d = %v, %v", i+1, released, err)
		}
	}

	f.wantState(user, 5, 7, 0, 0, "")
	f.wantNoHold(order)
	if _, err := f.hold(user, 2, 2); err != nil {
		t.Fatalf("hold after release: %v", err)
	}
}

func TestReleaseKeepsEarlierPurchasesAndNewerOrder(t *testing.T) {
	f := newStockFixture(t, 5, 5)
	ctx := context.Background()
	user := uuid.NewV7()
	f.rdb.Set(ctx, boughtKey(f.event, user), 2, 0)
	order, err := f.hold(user, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.rdb.Set(ctx, pendingKey(f.event, user), "newer", 0)

	if _, err := f.stock.Release(ctx, order); err != nil {
		t.Fatal(err)
	}
	f.wantState(user, 5, 5, 0, 2, "newer")
}

func TestReleaseInParallel(t *testing.T) {
	f := newStockFixture(t, 5, 5)
	user := uuid.NewV7()
	order, err := f.hold(user, 3, 1)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var released atomic.Int32
	for range 50 {
		wg.Go(func() {
			ok, err := f.stock.Release(context.Background(), order)
			if err != nil {
				t.Error(err)
			}
			if ok {
				released.Add(1)
			}
		})
	}
	wg.Wait()
	if released.Load() != 1 {
		t.Fatalf("released %d times, want 1", released.Load())
	}
	f.wantState(user, 5, 5, 0, 0, "")
}

func TestAdjust(t *testing.T) {
	f := newStockFixture(t, 5, 5)
	ctx := context.Background()
	steps := []struct {
		delta   int
		wantErr error
		want    int
	}{
		{3, nil, 8},
		{-8, nil, 0},
		{-1, ErrBelowHeld, 0},
		{2, nil, 2},
	}
	for _, step := range steps {
		if err := f.stock.Adjust(ctx, f.event, f.catA, step.delta); !errors.Is(err, step.wantErr) {
			t.Fatalf("adjust %d: err = %v, want %v", step.delta, err, step.wantErr)
		}
		f.wantInt(StockKey(f.event, f.catA), step.want)
	}
	f.wantInt(StockKey(f.event, f.catB), 5)
	if err := f.stock.Adjust(ctx, f.event, uuid.NewV7(), 1); err == nil {
		t.Fatal("adjusting unknown stock must fail")
	}
}

func TestAdjustWhileTicketsAreHeld(t *testing.T) {
	f := newStockFixture(t, 100, 1)
	var wg sync.WaitGroup
	var held atomic.Int32
	for range 200 {
		wg.Go(func() {
			if _, err := f.hold(uuid.NewV7(), 1, 0); err == nil {
				held.Add(1)
			} else if !errors.Is(err, ErrSoldOut) {
				t.Error(err)
			}
		})
	}
	quota := atomic.Int32{}
	quota.Store(100)
	for range 50 {
		wg.Go(func() {
			err := f.stock.Adjust(context.Background(), f.event, f.catA, -1)
			if err == nil {
				quota.Add(-1)
			} else if !errors.Is(err, ErrBelowHeld) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	f.wantInt(StockKey(f.event, f.catA), int(quota.Load()-held.Load()))
	if held.Load() > quota.Load() {
		t.Fatalf("%d held with a quota of %d", held.Load(), quota.Load())
	}
}

func TestCommitKeepsTicketsSold(t *testing.T) {
	f := newStockFixture(t, 5, 7)
	ctx := context.Background()
	user := uuid.NewV7()
	order, err := f.hold(user, 1, 2)
	if err != nil {
		t.Fatal(err)
	}

	for i, want := range []bool{true, false} {
		committed, err := f.stock.Commit(ctx, order)
		if err != nil || committed != want {
			t.Fatalf("commit %d = %v, %v", i+1, committed, err)
		}
	}
	f.wantState(user, 4, 5, 0, 3, "")
	f.wantNoHold(order)

	if released, err := f.stock.Release(ctx, order); err != nil || released {
		t.Fatalf("release after commit = %v, %v", released, err)
	}
	f.wantState(user, 4, 5, 0, 3, "")

	if _, err := f.hold(user, 2, 0); !errors.Is(err, ErrTicketLimit) {
		t.Fatalf("err = %v, want ErrTicketLimit", err)
	}
	if _, err := f.hold(user, 1, 0); err != nil {
		t.Fatalf("fourth ticket: %v", err)
	}
}

func TestCommitAndReleaseRace(t *testing.T) {
	for range 50 {
		t.Run("", func(t *testing.T) {
			f := newStockFixture(t, 5, 5)
			user := uuid.NewV7()
			order, err := f.hold(user, 2, 0)
			if err != nil {
				t.Fatal(err)
			}
			var committed, released bool
			var wg sync.WaitGroup
			wg.Go(func() { committed, _ = f.stock.Commit(context.Background(), order) })
			wg.Go(func() { released, _ = f.stock.Release(context.Background(), order) })
			wg.Wait()
			if committed == released {
				t.Fatalf("committed = %v, released = %v, exactly one must win", committed, released)
			}
			if committed {
				f.wantState(user, 3, 5, 0, 2, "")
			} else {
				f.wantState(user, 5, 5, 0, 0, "")
			}
		})
	}
}
