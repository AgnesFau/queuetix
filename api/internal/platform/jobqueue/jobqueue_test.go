package jobqueue

import (
	"slices"
	"sync"
	"testing"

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
