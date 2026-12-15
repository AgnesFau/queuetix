package request

import (
	"strings"
	"testing"
)

func TestCleanText(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		want   string
		wantOK bool
	}{
		{"trimmed", "  Konser  ", "Konser", true},
		{"at the limit", strings.Repeat("é", 10), strings.Repeat("é", 10), true},
		{"over the limit", strings.Repeat("é", 11), strings.Repeat("é", 11), false},
		{"blank", " ", "", false},
		{"control character", "a\x00b", "a\x00b", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := CleanText(tt.in, 10)
			if got != tt.want || ok != tt.wantOK {
				t.Fatalf("got %q, %v", got, ok)
			}
		})
	}
}
