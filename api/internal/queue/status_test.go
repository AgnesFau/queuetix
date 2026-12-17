package queue_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
	"github.com/AgnesFau/queuetix/api/internal/queue"
)

func (v *venue) status(eventID, user string, now time.Time) queue.Status {
	v.T.Helper()
	status, err := v.queue.Status(v.T.Context(), eventID, user, now)
	if err != nil {
		v.T.Fatal(err)
	}
	return status
}

func TestStatusFollowsTheQueue(t *testing.T) {
	v := newVenue(t)
	opens := time.Now().Add(time.Minute)
	e := v.newEvent(opens, 2, 10)
	v.join(e, opens.Add(-time.Second), "early")

	if got := v.status(e.ID, "early", opens.Add(-time.Second)); got.State != queue.StateWaitingOpen || got.Position != 0 || got.EstimatedWait != 0 {
		t.Fatalf("before the opening: %+v", got)
	}

	for i := range 4 {
		v.join(e, opens.Add(time.Duration(i+1)*time.Second), fmt.Sprintf("late-%d", i))
	}
	for i, user := range []string{"early", "late-0", "late-1", "late-2", "late-3"} {
		got := v.status(e.ID, user, opens)
		wait := time.Duration(i/2+1) * time.Second
		if got.State != queue.StateWaiting || got.Position != i+1 || got.EstimatedWait != wait {
			t.Errorf("%s: %+v, want position %d and wait %s", user, got, i+1, wait)
		}
	}
}

func TestStatusResponse(t *testing.T) {
	v := newVenue(t)
	user := uuid.NewV7()
	path := "/queue/" + v.Event.ID + "/status"

	wantError(t, v.do("", http.MethodGet, path), http.StatusUnauthorized, "unauthorized")
	wantError(t, v.do(user, http.MethodGet, path), http.StatusNotFound, "not_in_queue")
	wantError(t, v.do(user, http.MethodGet, "/queue/"+uuid.NewV7()+"/status"), http.StatusNotFound, "event_not_found")
	closed := v.newEvent(time.Now().Add(-2*time.Hour), 200, 10)
	wantError(t, v.do(user, http.MethodGet, "/queue/"+closed.ID+"/status"), http.StatusForbidden, "sale_closed")

	v.join(v.Event, time.Now(), user)
	rec := v.do(user, http.MethodGet, path)
	if want := `{"state":"waiting","position":1,"estimated_wait":1,"retry_after":3}`; rec.Code != http.StatusOK || rec.Body.String() != want {
		t.Fatalf("got %d %s, want %s", rec.Code, rec.Body, want)
	}
}

func TestPollingDoesNotReachTheDatabase(t *testing.T) {
	v := newVenue(t)
	v.join(v.Event, time.Now(), "ayu")
	v.status(v.Event.ID, "ayu", time.Now())
	v.Exec(`ALTER TABLE events RENAME TO events_away`)

	if got := v.status(v.Event.ID, "ayu", time.Now()); got.Position != 1 {
		t.Fatalf("status = %+v", got)
	}
}

func TestAdmittedBuyerGetsTheToken(t *testing.T) {
	v := newVenue(t)
	first, second := uuid.NewV7(), uuid.NewV7()
	opens := time.Now().Add(-10 * time.Minute)
	e := v.newEvent(opens, 1, 10)
	v.join(e, opens, first)
	v.join(e, opens.Add(time.Second), second)
	v.admit(opens)
	v.admit(opens.Add(time.Second))

	token := v.Redis.Get(t.Context(), "admitted:"+e.ID+":"+first).Val()
	want := `{"state":"admitted","position":null,"estimated_wait":null,"retry_after":null,"admission_token":"` + token + `"}`
	for range 2 {
		rec := v.do(first, http.MethodGet, "/queue/"+e.ID+"/status")
		if token == "" || rec.Code != http.StatusOK || rec.Body.String() != want || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("got %d %s, want %s", rec.Code, rec.Body, want)
		}
	}
	if got := v.status(e.ID, second, time.Now()); got.State != queue.StateWaiting || got.Position != 1 || got.Token != "" {
		t.Fatalf("second buyer: %+v", got)
	}

	v.Redis.Del(t.Context(), "admitted:"+e.ID+":"+first)
	wantError(t, v.do(first, http.MethodGet, "/queue/"+e.ID+"/status"), http.StatusNotFound, "not_in_queue")
}

func TestStatusNeverLosesABuyerBeingAdmitted(t *testing.T) {
	v := newVenue(t)
	opens := time.Now().Add(-10 * time.Minute)
	e := v.newEvent(opens, 100, 10)
	v.join(e, opens, "ayu")
	v.admit(opens)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 300 {
			if _, err := v.queue.Status(t.Context(), e.ID, "ayu", time.Now()); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	time.Sleep(5 * time.Millisecond)
	v.admit(opens.Add(time.Second))
	<-done
}
