package jobqueue

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/platform/testredis"
)

func TestEnqueueOncePerID(t *testing.T) {
	rdb := testredis.New(t)
	q := New(rdb, "mail")
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if err := q.Enqueue(t.Context(), "a"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err := q.Enqueue(t.Context(), "b"); err != nil {
		t.Fatal(err)
	}
	if got := rdb.LRange(t.Context(), "jobs:mail", 0, -1).Val(); !slices.Equal(got, []string{"b", "a"}) {
		t.Fatalf("jobs = %v", got)
	}
}

func (q *Queue) makeDue(t *testing.T) {
	t.Helper()
	for _, id := range q.rdb.ZRange(t.Context(), q.leasedKey(), 0, -1).Val() {
		q.rdb.ZAdd(t.Context(), q.leasedKey(), redis.Z{Score: 0, Member: id})
	}
}

func (q *Queue) wantEmpty(t *testing.T) {
	t.Helper()
	if n := q.rdb.Exists(t.Context(), q.pendingKey(), q.leasedKey(), q.attemptsKey()).Val(); n != 0 {
		t.Errorf("%d queue keys left", n)
	}
}

func TestProcessInOrder(t *testing.T) {
	q := New(testredis.New(t), "mail")
	want := []string{"a", "b", "c"}
	for _, id := range want {
		if err := q.Enqueue(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for more := true; more; {
		var err error
		more, err = q.Process(t.Context(), func(_ context.Context, id string) error {
			got = append(got, id)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("processed %v, want %v", got, want)
	}
	q.wantEmpty(t)
}

func TestFailedJobIsRetriedThenBuried(t *testing.T) {
	q := New(testredis.New(t), "mail")
	if err := q.Enqueue(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	broken := errors.New("smtp down")
	calls := 0
	fail := func(context.Context, string) error { calls++; return broken }

	for i := range maxAttempts {
		if _, err := q.Process(t.Context(), fail); !errors.Is(err, broken) {
			t.Fatalf("attempt %d: err = %v", i+1, err)
		}
		if _, err := q.Process(t.Context(), fail); err != nil || calls != i+1 {
			t.Fatalf("job ran again before its retry time: %d calls, %v", calls, err)
		}
		q.makeDue(t)
	}
	q.wantEmpty(t)
	if dead := q.rdb.LRange(t.Context(), q.deadKey(), 0, -1).Val(); !slices.Equal(dead, []string{"a"}) {
		t.Fatalf("dead jobs = %v", dead)
	}
}

func TestJobOfACrashedWorkerIsRetried(t *testing.T) {
	q := New(testredis.New(t), "mail")
	if err := q.Enqueue(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i, at := range []time.Time{now, now.Add(lease + time.Second)} {
		if id, attempt, err := q.claim(t.Context(), at); err != nil || id != "a" || attempt != i+1 {
			t.Fatalf("claim %d = %q, attempt %d, %v", i+1, id, attempt, err)
		}
		if _, _, err := q.claim(t.Context(), at.Add(lease-time.Second)); !errors.Is(err, redis.Nil) {
			t.Fatalf("leased job claimed again: %v", err)
		}
	}
}

func TestWorkersDoNotShareJobs(t *testing.T) {
	const jobs = 100
	q := New(testredis.New(t), "mail")
	for i := range jobs {
		if err := q.Enqueue(t.Context(), string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	seen := map[string]int{}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for more := true; more; {
				var err error
				more, err = q.Process(t.Context(), func(_ context.Context, id string) error {
					mu.Lock()
					defer mu.Unlock()
					seen[id]++
					return nil
				})
				if err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if len(seen) != jobs {
		t.Fatalf("%d jobs processed, want %d", len(seen), jobs)
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("job %q processed %d times", id, n)
		}
	}
}

func TestRetryDelay(t *testing.T) {
	for attempt, want := range map[int]time.Duration{1: 30 * time.Second, 2: time.Minute, 4: 4 * time.Minute, 7: 30 * time.Minute, 9: 30 * time.Minute} {
		if got := retryDelay(attempt); got != want {
			t.Errorf("retryDelay(%d) = %s, want %s", attempt, got, want)
		}
	}
}
