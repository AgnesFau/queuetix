package uuid

import "testing"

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
