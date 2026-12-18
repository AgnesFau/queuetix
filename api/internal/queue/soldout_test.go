package queue_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/booking"
	"github.com/AgnesFau/queuetix/api/internal/event"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
	"github.com/AgnesFau/queuetix/api/internal/queue"
)

type sale struct {
	*venue
	e   event.Event
	now time.Time
}

func (v *venue) sell(rate, quota int) *sale {
	opens := time.Now().Add(-10 * time.Minute)
	s := &sale{venue: v, e: v.newEvent(opens, rate, quota), now: opens}
	s.admit(opens)
	return s
}

func (s *sale) second() {
	s.T.Helper()
	s.now = s.now.Add(time.Second)
	s.admit(s.now)
}

func (s *sale) hold(user string, quantity int) string {
	s.T.Helper()
	id := uuid.NewV7()
	category := testValue(s, `SELECT id::text FROM ticket_categories WHERE event_id = $1`, s.e.ID)
	err := s.Stock.Hold(s.T.Context(), booking.Hold{
		OrderID: id, EventID: s.e.ID, UserID: user, Items: map[string]int{category: quantity}, ExpiresAt: time.Now().Add(time.Minute),
	})
	if err != nil {
		s.T.Fatal(err)
	}
	return id
}

func (s *sale) release(orderID string) {
	s.T.Helper()
	if ok, err := s.Stock.Release(s.T.Context(), orderID); err != nil || !ok {
		s.T.Fatalf("release = %t, %v", ok, err)
	}
}

func (s *sale) commit(orderID string) {
	s.T.Helper()
	if ok, err := s.Stock.Commit(s.T.Context(), orderID); err != nil || !ok {
		s.T.Fatalf("commit = %t, %v", ok, err)
	}
}

func testValue(s *sale, sql string, args ...any) string {
	s.T.Helper()
	var value string
	if err := s.Pool.QueryRow(s.T.Context(), sql, args...).Scan(&value); err != nil {
		s.T.Fatal(err)
	}
	return value
}

func (s *sale) wantState(user, state string) queue.Status {
	s.T.Helper()
	got := s.status(s.e.ID, user, s.now)
	if got.State != state {
		s.T.Fatalf("%s: %+v, want %s", user, got, state)
	}
	return got
}

func TestQueuePausesWhileStockIsHeld(t *testing.T) {
	s := newVenue(t).sell(1, 4)
	held := s.hold("buyer", 4)
	s.join(s.e, s.now, "ayu")
	s.join(s.e, s.now.Add(time.Millisecond), "budi")

	s.second()
	s.second()
	if got := s.wantState("ayu", queue.StatePaused); got.Position != 1 || got.EstimatedWait != 0 || got.RetryAfter == 0 {
		t.Fatalf("paused status = %+v", got)
	}

	s.release(held)
	s.second()
	s.wantState("ayu", queue.StateAdmitted)
	s.wantState("budi", queue.StateWaiting)
}

func TestQueueClosesWhenEverythingIsSold(t *testing.T) {
	s := newVenue(t).sell(1, 4)
	s.join(s.e, s.now, "ayu")
	s.join(s.e, s.now.Add(time.Millisecond), "budi")
	s.second()
	s.wantState("ayu", queue.StateAdmitted)
	held := s.hold("buyer", 4)
	s.second()
	s.wantState("budi", queue.StatePaused)

	s.commit(held)
	s.second()

	for _, user := range []string{"ayu", "budi", "never-joined"} {
		if got := s.wantState(user, queue.StateSoldOut); got.RetryAfter != 0 || got.Token != "" || got.Position != 0 {
			t.Errorf("%s: %+v", user, got)
		}
	}
	if left := s.order(s.e); len(left) != 0 {
		t.Fatalf("queue is not closed: %v", left)
	}
	wantError(t, s.do(uuid.NewV7(), http.MethodPost, "/queue/"+s.e.ID+"/join"), http.StatusConflict, "event_sold_out")

	category := testValue(s, `SELECT id::text FROM ticket_categories WHERE event_id = $1`, s.e.ID)
	if err := s.Stock.Adjust(t.Context(), s.e.ID, category, 2); err != nil {
		t.Fatal(err)
	}
	s.second()
	s.join(s.e, s.now, "budi")
	s.second()
	s.wantState("budi", queue.StateAdmitted)
}

func TestQueueStaysOpenWhileOneCategoryHasStock(t *testing.T) {
	v := newVenue(t)
	s := &sale{venue: v, e: v.Event, now: time.Now()}
	s.admit(s.now)
	v.Exec(`INSERT INTO ticket_categories (event_id, name, price, quota) VALUES ($1, 'Tribun', 1000, 5)`, v.Event.ID)
	second := testValue(s, `SELECT id::text FROM ticket_categories WHERE event_id = $1 AND name = 'Tribun'`, v.Event.ID)
	v.Redis.Set(t.Context(), booking.StockKey(v.Event.ID, v.Category.ID), 0, 0)
	v.Redis.Set(t.Context(), booking.StockKey(v.Event.ID, second), 1, 0)

	v.join(v.Event, s.now, "ayu")
	s.second()
	s.wantState("ayu", queue.StateAdmitted)
}

func TestMissingStockDoesNotBlockOtherEvents(t *testing.T) {
	v := newVenue(t)
	s := v.sell(10, 4)
	v.Redis.Del(t.Context(), booking.StockKey(v.Event.ID, v.Category.ID))
	v.join(v.Event, s.now, "ayu")
	v.join(s.e, s.now, "budi")

	now := time.Now()
	first := v.admitter.Admit(t.Context(), now)
	second := v.admitter.Admit(t.Context(), now.Add(time.Second))
	if err := errors.Join(first, second); err == nil {
		t.Fatal("missing stock is not reported")
	}
	if got := v.status(v.Event.ID, "ayu", now); got.State != queue.StateWaiting {
		t.Fatalf("ayu: %+v, want waiting", got)
	}
	if got := v.status(s.e.ID, "budi", now); got.State != queue.StateAdmitted {
		t.Fatalf("budi: %+v, want admitted", got)
	}
}
