package uuid

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestValid(t *testing.T) {
	tests := map[string]bool{
		"01a27a17-ef3e-7d01-851e-73f2cf6ec8b2":   true,
		"01A27A17-EF3E-7D01-851E-73F2CF6EC8B2":   true,
		"01a27a17ef3e7d01851e73f2cf6ec8b2":       false,
		"01a27a17-ef3e-7d01-851e-73f2cf6ec8bg":   false,
		"01a27a17-ef3e-7d01-851e_73f2cf6ec8b2":   false,
		"{01a27a17-ef3e-7d01-851e-73f2cf6ec8b2}": false,
		"":                                       false,
	}
	for in, want := range tests {
		if got := Valid(in); got != want {
			t.Errorf("Valid(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestNewV7(t *testing.T) {
	before := time.Now().UnixMilli()
	id, other := NewV7(), NewV7()
	after := time.Now().UnixMilli()

	if !Valid(id) || id == other {
		t.Fatalf("ids = %q, %q", id, other)
	}
	if id[14] != '7' || !strings.ContainsRune("89ab", rune(id[19])) {
		t.Fatalf("%q is not a version 7 UUID", id)
	}
	ms, err := strconv.ParseInt(id[:8]+id[9:13], 16, 64)
	if err != nil || ms < before || ms > after {
		t.Fatalf("timestamp = %d, want between %d and %d (%v)", ms, before, after, err)
	}
}
