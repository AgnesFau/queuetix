package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct horse")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	tests := []struct {
		name         string
		hash         string
		password     string
		wantErr      bool
		wantMismatch bool
	}{
		{"correct", hash, "correct horse", false, false},
		{"wrong", hash, "correct horsf", true, true},
		{"empty password", hash, "", true, true},
		{"broken hash", "not-a-hash", "correct horse", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := VerifyPassword(tt.hash, tt.password)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got := errors.Is(err, ErrPasswordMismatch); got != tt.wantMismatch {
				t.Fatalf("mismatch = %v, want %v (%v)", got, tt.wantMismatch, err)
			}
		})
	}
}

func TestHashPasswordIsSalted(t *testing.T) {
	a, errA := HashPassword("same password")
	b, errB := HashPassword("same password")
	if errA != nil || errB != nil {
		t.Fatalf("HashPassword: %v, %v", errA, errB)
	}
	if a == b {
		t.Fatal("two hashes of the same password are equal")
	}
}

func TestHashPasswordLengthLimit(t *testing.T) {
	if _, err := HashPassword(strings.Repeat("a", MaxPasswordBytes)); err != nil {
		t.Fatalf("max length rejected: %v", err)
	}
	if _, err := HashPassword(strings.Repeat("a", MaxPasswordBytes+1)); err == nil {
		t.Fatal("expected error above the bcrypt limit, got nil")
	}
}
