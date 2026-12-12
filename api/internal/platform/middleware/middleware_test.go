package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/logger"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

// newEngine builds an engine with RequestID + AccessLog and a few test routes.
// /echo returns the request ID the handler sees in its context.
func newEngine(buf *bytes.Buffer) *gin.Engine {
	r := gin.New()
	r.Use(RequestID(), AccessLog(logger.New(buf, slog.LevelInfo)))
	r.GET("/echo", func(c *gin.Context) {
		c.String(http.StatusOK, logger.RequestID(c.Request.Context()))
	})
	r.GET("/fail", func(c *gin.Context) {
		c.Status(http.StatusInternalServerError)
	})
	return r
}

func do(r http.Handler, path string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestRequestID(t *testing.T) {
	tests := []struct {
		name     string
		incoming string // "" means header not sent
		wantSame bool   // incoming value must be reused
	}{
		{"generated when missing", "", false},
		{"valid incoming reused", "nginx-req.123_ABC", true},
		{"too long replaced", strings.Repeat("a", maxRequestIDLen+1), false},
		{"bad characters replaced", "abc\ninjected", false},
		{"space replaced", "abc def", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			h := map[string]string{}
			if tt.incoming != "" {
				h[RequestIDHeader] = tt.incoming
			}

			rec := do(newEngine(&buf), "/echo", h)

			got := rec.Header().Get(RequestIDHeader)
			if !validRequestID(got) {
				t.Fatalf("response request id %q is not valid", got)
			}
			if tt.wantSame != (got == tt.incoming) {
				t.Fatalf("request id = %q, incoming %q, wantSame %v", got, tt.incoming, tt.wantSame)
			}
			if body := rec.Body.String(); body != got {
				t.Fatalf("handler saw request id %q, response header has %q", body, got)
			}
		})
	}
}

func TestRequestIDUnique(t *testing.T) {
	var buf bytes.Buffer
	r := newEngine(&buf)
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id := do(r, "/echo", nil).Header().Get(RequestIDHeader)
		if seen[id] {
			t.Fatalf("duplicate request id %q", id)
		}
		seen[id] = true
	}
}

func TestAccessLog(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus float64
		wantLevel  string
		wantRoute  string
	}{
		{"ok", "/echo?token=secret", 200, "INFO", "/echo"},
		{"server error", "/fail", 500, "ERROR", "/fail"},
		{"not found", "/nope", 404, "INFO", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			rec := do(newEngine(&buf), tt.path, nil)

			lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
			if len(lines) != 1 {
				t.Fatalf("got %d log lines, want 1:\n%s", len(lines), buf.String())
			}
			if strings.Contains(lines[0], "secret") {
				t.Fatalf("query string leaked into log: %s", lines[0])
			}
			var m map[string]any
			if err := json.Unmarshal([]byte(lines[0]), &m); err != nil {
				t.Fatalf("log line is not JSON: %v\n%s", err, lines[0])
			}

			if m["request_id"] != rec.Header().Get(RequestIDHeader) {
				t.Fatalf("request_id = %v, want %q", m["request_id"], rec.Header().Get(RequestIDHeader))
			}
			if m["status"] != tt.wantStatus || m["level"] != tt.wantLevel || m["route"] != tt.wantRoute {
				t.Fatalf("status/level/route = %v/%v/%v, want %v/%v/%q",
					m["status"], m["level"], m["route"], tt.wantStatus, tt.wantLevel, tt.wantRoute)
			}
			for _, k := range []string{"method", "path", "duration_ms", "bytes", "client_ip"} {
				if _, ok := m[k]; !ok {
					t.Fatalf("missing %q in %v", k, m)
				}
			}
		})
	}
}
