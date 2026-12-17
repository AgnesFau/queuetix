package queue_test

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"
)

func users(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s-%04d", prefix, i)
	}
	return out
}

func TestAdmissionRate(t *testing.T) {
	tests := []struct {
		rate    int
		tick    time.Duration
		seconds int
	}{
		{200, 200 * time.Millisecond, 3},
		{200, 70 * time.Millisecond, 3},
		{7, 200 * time.Millisecond, 10},
		{1, 300 * time.Millisecond, 10},
	}
	v := newVenue(t)
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d per second every %s", tt.rate, tt.tick), func(t *testing.T) {
			opens := time.Now().Add(-30 * time.Minute)
			e := v.newEvent(opens, tt.rate, 100)
			total := tt.rate * (tt.seconds + 5)
			v.join(e, opens, users("u", total)...)

			for at := time.Duration(0); at <= time.Duration(tt.seconds)*time.Second; at += tt.tick {
				v.admit(opens.Add(at))
			}
			admitted, want := total-len(v.order(e)), tt.rate*tt.seconds
			if slack := int(float64(tt.rate)*tt.tick.Seconds()) + 1; admitted > want || admitted < want-slack {
				t.Fatalf("admitted %d in %d seconds, want %d (at most %d fewer)", admitted, tt.seconds, want, slack)
			}
		})
	}
}

func TestAdmissionRateHoldsWithManyWorkers(t *testing.T) {
	v := newVenue(t)
	opens := time.Now().Add(-30 * time.Minute)
	e := v.newEvent(opens, 100, 100)
	v.join(e, opens, users("u", 300)...)
	v.admit(opens)

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if err := v.admitter.Admit(t.Context(), opens.Add(time.Second)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if left := len(v.order(e)); left != 200 {
		t.Fatalf("%d left, want 200", left)
	}
}

func TestAdmissionDoesNotCatchUpAfterAnOutage(t *testing.T) {
	v := newVenue(t)
	opens := time.Now().Add(-30 * time.Minute)
	e := v.newEvent(opens, 10, 100)
	v.join(e, opens, users("u", 100)...)
	v.admit(opens)
	v.admit(opens.Add(30 * time.Second))
	if left := len(v.order(e)); left != 85 {
		t.Fatalf("%d left, want 85", left)
	}
}

func TestAdmissionFollowsTheSale(t *testing.T) {
	v := newVenue(t)
	opens := time.Now().Add(5 * time.Minute)
	e := v.newEvent(opens, 10, 100)
	waiting := users("u", 5)
	v.join(e, opens.Add(-time.Minute), waiting...)

	v.admit(opens.Add(-2 * time.Second))
	v.admit(opens.Add(-time.Second))
	if left := len(v.order(e)); left != 5 {
		t.Fatalf("%d left before the sale opens, want 5", left)
	}
	v.admit(opens)
	v.admit(opens.Add(time.Second))
	if left := v.order(e); len(left) != 0 {
		t.Fatalf("still waiting: %v", left)
	}
	tokens := make([]string, len(waiting))
	for i, user := range waiting {
		key := "admitted:" + e.ID + ":" + user
		tokens[i] = v.Redis.Get(t.Context(), key).Val()
		if ttl := v.Redis.TTL(t.Context(), key).Val(); tokens[i] == "" || ttl < 9*time.Minute || ttl > 10*time.Minute {
			t.Errorf("%s: token %q lives %s", user, tokens[i], ttl)
		}
	}
	slices.Sort(tokens)
	if len(slices.Compact(tokens)) != len(waiting) {
		t.Error("buyers share a token")
	}

	v.join(e, opens.Add(2*time.Second), waiting[0])
	if left := v.order(e); len(left) != 0 {
		t.Fatalf("an admitted buyer is queued again: %v", left)
	}
}
