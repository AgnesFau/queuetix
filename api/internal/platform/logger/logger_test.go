package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
)

func decode(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("log line is not JSON: %v\n%s", err, b)
	}
	return m
}

func TestLoggerRequestID(t *testing.T) {
	tests := []struct {
		name   string
		ctx    context.Context
		wantID string // "" means the attribute must be absent
	}{
		{"with request id", WithRequestID(context.Background(), "abc-123"), "abc-123"},
		{"without request id", context.Background(), ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			log := New(&buf, slog.LevelInfo).With("component", "test")

			log.InfoContext(tt.ctx, "hello", "k", "v")

			m := decode(t, buf.Bytes())
			if m["msg"] != "hello" || m["k"] != "v" || m["component"] != "test" {
				t.Fatalf("unexpected record: %v", m)
			}
			got, ok := m["request_id"]
			if tt.wantID == "" {
				if ok {
					t.Fatalf("request_id = %v, want absent", got)
				}
				return
			}
			if got != tt.wantID {
				t.Fatalf("request_id = %v, want %q", got, tt.wantID)
			}
		})
	}
}

func TestLoggerLevel(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, slog.LevelInfo)

	log.Debug("hidden")
	if buf.Len() != 0 {
		t.Fatalf("debug record written at info level: %s", buf.String())
	}
}

func TestRequestIDEmpty(t *testing.T) {
	if got := RequestID(context.Background()); got != "" {
		t.Fatalf("RequestID = %q, want empty", got)
	}
}
