package queue_test

import (
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

func TestJoinTwiceKeepsOneEntry(t *testing.T) {
	v := newVenue(t)
	user := uuid.NewV7()
	path := "/queue/" + v.Event.ID + "/join"

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if rec := v.do(user, http.MethodPost, path); rec.Code != http.StatusNoContent {
				t.Errorf("status = %d: %s", rec.Code, rec.Body)
			}
		})
	}
	wg.Wait()
	score := v.Redis.ZScore(t.Context(), "queue:"+v.Event.ID, user).Val()
	v.join(v.Event, time.Now().Add(time.Minute), user)

	if got := v.order(v.Event); !slices.Equal(got, []string{user}) {
		t.Fatalf("queue = %v, want only %s", got, user)
	}
	if got := v.Redis.ZScore(t.Context(), "queue:"+v.Event.ID, user).Val(); got != score {
		t.Fatalf("score changed from %f to %f", score, got)
	}
}

func TestPreQueueIsShuffledAndGoesFirst(t *testing.T) {
	v := newVenue(t)
	opens := time.Now().Add(time.Hour)
	e := v.newEvent(opens, 200, 10)

	var early, late []string
	for i := range 50 {
		early = append(early, fmt.Sprintf("early-%02d", i))
		late = append(late, fmt.Sprintf("late-%02d", i))
	}
	for i, user := range late {
		v.join(e, opens.Add(time.Duration(i)*time.Millisecond), user)
	}
	for i, user := range early {
		v.join(e, opens.Add(-15*time.Minute+time.Duration(i)*time.Second), user)
	}

	got := v.order(e)
	if !slices.Equal(got[50:], late) {
		t.Fatalf("users who came after the opening are not in order: %v", got[50:])
	}
	if slices.Equal(got[:50], early) {
		t.Fatal("pre-queue kept the order of arrival")
	}
	slices.Sort(got[:50])
	if !slices.Equal(got[:50], early) {
		t.Fatalf("front of the queue = %v", got[:50])
	}
}

func TestJoinRejected(t *testing.T) {
	v := newVenue(t)
	user := uuid.NewV7()
	tooEarly := v.newEvent(time.Now().Add(15*time.Minute+10*time.Second), 200, 10)
	closed := v.newEvent(time.Now().Add(-2*time.Hour), 200, 10)

	wantError(t, v.do(user, http.MethodPost, "/queue/"+tooEarly.ID+"/join"), http.StatusForbidden, "queue_not_open")
	wantError(t, v.do(user, http.MethodPost, "/queue/"+closed.ID+"/join"), http.StatusForbidden, "sale_closed")
	wantError(t, v.do(user, http.MethodPost, "/queue/"+uuid.NewV7()+"/join"), http.StatusNotFound, "event_not_found")
	wantError(t, v.do(user, http.MethodPost, "/queue/nope/join"), http.StatusNotFound, "event_not_found")
	wantError(t, v.do("", http.MethodPost, "/queue/"+v.Event.ID+"/join"), http.StatusUnauthorized, "unauthorized")

	v.Exec(`UPDATE events SET status = 'DRAFT' WHERE id = $1`, v.Event.ID)
	wantError(t, v.do(user, http.MethodPost, "/queue/"+v.Event.ID+"/join"), http.StatusNotFound, "event_not_found")
	if keys := v.Redis.Keys(t.Context(), "queue:*").Val(); len(keys) != 0 {
		t.Fatalf("queues created: %v", keys)
	}
}
