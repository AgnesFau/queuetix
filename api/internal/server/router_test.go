package server

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

func newTestRouter(t *testing.T, log *slog.Logger, trusted []string, checks ...HealthCheck) *gin.Engine {
	t.Helper()
	r, err := NewRouter(log, trusted, checks...)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	return r
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		name    string
		trusted []string
		want    string
	}{
		{"header ignored without trusted proxies", nil, "172.18.0.5"},
		{"header used from trusted proxy", []string{"172.16.0.0/12"}, "203.0.113.7"},
		{"header ignored from untrusted peer", []string{"10.0.0.0/8"}, "172.18.0.5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := newTestRouter(t, slog.New(slog.DiscardHandler), tt.trusted)
			router.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/ip", nil)
			req.RemoteAddr = "172.18.0.5:4000"
			req.Header.Set("X-Forwarded-For", "203.0.113.7")

			router.ServeHTTP(rec, req)

			if rec.Body.String() != tt.want {
				t.Fatalf("client IP = %q, want %q", rec.Body.String(), tt.want)
			}
		})
	}
}

func TestHealthz(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   string
	}{
		{"healthz ok", http.MethodGet, "/healthz", http.StatusOK, `{"status":"ok"}`},
		{"unknown route", http.MethodGet, "/nope", http.StatusNotFound, `{"code":"not_found","message":"route not found"}`},
		{"wrong method", http.MethodPost, "/healthz", http.StatusMethodNotAllowed, `{"code":"method_not_allowed","message":"method not allowed"}`},
	}

	router := newTestRouter(t, slog.New(slog.DiscardHandler), nil)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, tt.path, nil)

			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantBody != "" && rec.Body.String() != tt.wantBody {
				t.Fatalf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
			if rec.Header().Get("X-Request-ID") == "" {
				t.Fatal("missing X-Request-ID response header")
			}
		})
	}
}
