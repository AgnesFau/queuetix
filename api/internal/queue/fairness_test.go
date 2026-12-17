package queue_test

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/event"
	"github.com/AgnesFau/queuetix/api/internal/queue"
)

func (v *venue) admissionOrder(e event.Event, from time.Time, candidates []string) []string {
	v.T.Helper()
	var admitted []string
	for i := range len(candidates) + 1 {
		v.admit(from.Add(time.Duration(i) * time.Second))
		for _, user := range candidates {
			if !slices.Contains(admitted, user) && v.Redis.Exists(v.T.Context(), "admitted:"+e.ID+":"+user).Val() == 1 {
				admitted = append(admitted, user)
			}
		}
	}
	return admitted
}

func TestBuyersAreAdmittedInTheOrderTheyCame(t *testing.T) {
	v := newVenue(t)
	opens := time.Now().Add(-10 * time.Minute)
	e := v.newEvent(opens, 1, 100)
	buyers := users("u", 20)
	for i, user := range buyers {
		v.join(e, opens.Add(time.Duration(i+1)*time.Millisecond), user)
	}
	if got := v.admissionOrder(e, opens.Add(time.Second), buyers); !slices.Equal(got, buyers) {
		t.Fatalf("admitted in order %v", got)
	}
}

func TestPreQueueIsAdmittedFirstInRandomOrder(t *testing.T) {
	v := newVenue(t)
	opens := time.Now().Add(-10 * time.Minute)
	e := v.newEvent(opens, 1, 100)
	early, late := users("early", 20), users("late", 5)
	for i, user := range early {
		v.join(e, opens.Add(-10*time.Minute+time.Duration(i)*time.Second), user)
	}
	for i, user := range late {
		v.join(e, opens.Add(time.Duration(i)*time.Millisecond), user)
	}

	got := v.admissionOrder(e, opens, slices.Concat(early, late))
	if len(got) != 25 || !slices.Equal(got[20:], late) {
		t.Fatalf("admitted in order %v, want the 5 late buyers last", got)
	}
	if slices.Equal(got[:20], early) {
		t.Fatal("pre-queue was admitted in the order of arrival")
	}
}

func TestEventsDoNotShareAQueue(t *testing.T) {
	v := newVenue(t)
	opens := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	busy := &sale{venue: v, e: v.newEvent(opens, 100, 4), now: opens}
	quiet := &sale{venue: v, e: v.newEvent(opens, 1, 4), now: opens}
	v.admit(opens)
	everyone := users("u", 250)

	var wg sync.WaitGroup
	for _, user := range everyone {
		wg.Go(func() {
			if err := v.queue.Join(t.Context(), busy.e.ID, user, opens); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	v.join(quiet.e, opens, "ayu")
	v.join(quiet.e, opens.Add(time.Millisecond), "budi", everyone[0])

	if got := v.status(quiet.e.ID, "ayu", opens); got.Position != 1 {
		t.Fatalf("ayu: %+v, want to be first", got)
	}
	v.admit(busy.now.Add(time.Second))
	if left := len(v.order(busy.e)); left != 150 {
		t.Fatalf("%d left in the busy queue, want 150", left)
	}
	if left := len(v.order(quiet.e)); left != 2 {
		t.Fatalf("%d left in the quiet queue, want 2", left)
	}

	busy.commit(busy.hold("buyer", 4))
	v.admit(busy.now.Add(2 * time.Second))
	if got := v.status(busy.e.ID, everyone[0], time.Now()); got.State != queue.StateSoldOut {
		t.Fatalf("busy event: %+v", got)
	}
	if left := len(v.order(quiet.e)); left != 1 {
		t.Fatalf("selling out one event changed the other queue: %d left, want 1", left)
	}
	if got := v.status(quiet.e.ID, "ayu", time.Now()); got.State != queue.StateAdmitted {
		t.Fatalf("ayu: %+v", got)
	}
}
