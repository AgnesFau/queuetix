package redisclient

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestSlogAdapterWritesJSON(t *testing.T) {
	var buf bytes.Buffer
	a := slogAdapter{log: slog.New(slog.NewJSONHandler(&buf, nil))}

	a.Printf(context.Background(), "dial failed after %d attempts", 5)

	var line struct {
		Level  string `json:"level"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("not JSON: %v (%s)", err, buf.String())
	}
	if line.Level != "WARN" || line.Detail != "dial failed after 5 attempts" {
		t.Fatalf("unexpected line: %+v", line)
	}
}
