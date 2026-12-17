package queue_test

import (
	"testing"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/platform/testredis"
	"github.com/AgnesFau/queuetix/api/internal/queue"
)

func TestAdmissionToken(t *testing.T) {
	ctx, rdb := t.Context(), testredis.New(t)
	admissions := queue.NewAdmissions(rdb)
	token, err := admissions.Issue(ctx, "e1", "ayu")
	if err != nil {
		t.Fatal(err)
	}
	other, err := admissions.Issue(ctx, "e1", "budi")
	if err != nil || other == token {
		t.Fatalf("second token = %q (%v), first = %q", other, err, token)
	}
	valid := func(event, user, token string) bool {
		t.Helper()
		ok, err := admissions.Valid(ctx, event, user, token)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	for range 2 {
		if !valid("e1", "ayu", token) {
			t.Fatal("token is refused")
		}
	}
	if valid("e2", "ayu", token) || valid("e1", "budi", token) || valid("e1", "ayu", "") || valid("e1", "citra", "") {
		t.Fatal("a token works for another event or user, or an empty one works")
	}

	key := "admitted:e1:ayu"
	if ttl := rdb.TTL(ctx, key).Val(); ttl <= 10*time.Minute-5*time.Second || ttl > 10*time.Minute {
		t.Fatalf("token lives %s, want 10 minutes", ttl)
	}
	rdb.PExpire(ctx, key, time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	if valid("e1", "ayu", token) {
		t.Fatal("expired token is accepted")
	}
}
