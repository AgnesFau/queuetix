package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/logger"
)

// logLines decodes every JSON log line in buf.
func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("log line is not JSON: %v\n%s", err, l)
		}
		out = append(out, m)
	}
	return out
}

func newRecoveryEngine(buf *bytes.Buffer) *gin.Engine {
	log := logger.New(buf, slog.LevelInfo)
	r := gin.New()
	r.Use(RequestID(), AccessLog(log), Recovery(log))
	r.GET("/panic", func(c *gin.Context) { panic("boom") })
	r.GET("/panic-after-write", func(c *gin.Context) {
		c.String(http.StatusOK, "partial")
		panic("late boom")
	})
	r.GET("/abort", func(c *gin.Context) { panic(http.ErrAbortHandler) })
	return r
}

func TestRecovery(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   string
		wantPanic  string
	}{
		{"panic becomes 500", "/panic", 500, `{"code":"internal_error","message":"internal server error"}`, "boom"},
		{"panic after write keeps response", "/panic-after-write", 200, "partial", "late boom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			rec := do(newRecoveryEngine(&buf), tt.path, nil)

			if rec.Code != tt.wantStatus || rec.Body.String() != tt.wantBody {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body.String(), tt.wantStatus, tt.wantBody)
			}

			lines := logLines(t, &buf)
			if len(lines) != 2 {
				t.Fatalf("got %d log lines, want 2 (panic + access):\n%s", len(lines), buf.String())
			}
			reqID := rec.Header().Get(RequestIDHeader)

			p := lines[0]
			if p["msg"] != "panic recovered" || p["level"] != "ERROR" || p["panic"] != tt.wantPanic {
				t.Fatalf("unexpected panic log: %v", p)
			}
			if p["request_id"] != reqID {
				t.Fatalf("panic log request_id = %v, want %q", p["request_id"], reqID)
			}
			if s, _ := p["stack"].(string); !strings.Contains(s, "recovery_test.go") {
				t.Fatalf("stack does not point at the panicking handler: %q", s)
			}

			a := lines[1]
			if a["msg"] != "http request" || a["status"] != float64(tt.wantStatus) {
				t.Fatalf("unexpected access log: %v", a)
			}
			if e, _ := a["error"].(string); !strings.Contains(e, tt.wantPanic) {
				t.Fatalf("access log error = %q, want it to mention %q", e, tt.wantPanic)
			}
		})
	}
}

func TestRecoveryRepanicsAbortHandler(t *testing.T) {
	var buf bytes.Buffer
	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler {
			t.Fatalf("recovered %v, want http.ErrAbortHandler", rec)
		}
	}()
	do(newRecoveryEngine(&buf), "/abort", nil)
	t.Fatal("expected panic to propagate")
}

func TestRecoveryNoPanic(t *testing.T) {
	var buf bytes.Buffer
	r := gin.New()
	r.Use(Recovery(logger.New(&buf, slog.LevelInfo)))
	r.GET("/ok", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	rec := do(r, "/ok", nil)

	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
	if buf.Len() != 0 {
		t.Fatalf("unexpected log output: %s", buf.String())
	}
}
