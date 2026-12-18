package queue

import (
	"testing"
	"time"
)

func TestRetryInQueue(t *testing.T) {
	tests := []struct {
		position, rate int
		want           time.Duration
	}{
		{1, 200, 3 * time.Second},
		{2_400, 200, 3 * time.Second},
		{4_000, 200, 5 * time.Second},
		{10_000, 200, 12 * time.Second},
		{12_000, 200, 15 * time.Second},
		{1_000_000, 200, 15 * time.Second},
		{20, 1, 5 * time.Second},
	}
	for _, tt := range tests {
		if got := retryInQueue(tt.position, tt.rate); got != tt.want {
			t.Errorf("position %d at %d/s: %s, want %s", tt.position, tt.rate, got, tt.want)
		}
	}

	previous := time.Duration(0)
	for position := 1; position <= 20_000; position++ {
		got := retryInQueue(position, 200)
		if got < previous {
			t.Fatalf("position %d polls every %s, sooner than the position before it (%s)", position, got, previous)
		}
		previous = got
	}
}

func TestRetryBeforeOpening(t *testing.T) {
	for remaining, want := range map[time.Duration]time.Duration{
		15 * time.Minute: 15 * time.Second,
		31 * time.Second: 15 * time.Second,
		30 * time.Second: 5 * time.Second,
		time.Millisecond: 5 * time.Second,
	} {
		if got := retryBeforeOpening(remaining); got != want {
			t.Errorf("%s left: %s, want %s", remaining, got, want)
		}
	}
}
