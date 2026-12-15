package redisclient

import (
	"context"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name         string
		url          string
		password     string
		wantPassword string
		wantErr      bool
	}{
		{"password from url", "redis://:fromurl@localhost:6379/0", "", "fromurl", false},
		{"separate password wins", "redis://:fromurl@localhost:6379/0", "p@ss/w:rd#1", "p@ss/w:rd#1", false},
		{"no password", "redis://localhost:6379", "", "", false},
		{"wrong scheme", "http://localhost:6379", "", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := New(tt.url, tt.password)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			defer func() { _ = client.Close() }()

			if got := client.Options().Password; got != tt.wantPassword {
				t.Fatalf("password = %q, want %q", got, tt.wantPassword)
			}
		})
	}
}

func TestPingFailsWhenUnreachable(t *testing.T) {
	client, err := New("redis://127.0.0.1:1", "")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := Ping(client)(ctx); err == nil {
		t.Fatal("expected ping error, got nil")
	}
}
