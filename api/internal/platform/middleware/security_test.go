package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSecurityHeaders(t *testing.T) {
	r := gin.New()
	r.Use(SecurityHeaders())
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	for name, want := range map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Referrer-Policy":              "no-referrer",
		"Content-Security-Policy":      "default-src 'none'; frame-ancestors 'none'",
		"Cross-Origin-Resource-Policy": "same-origin",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestCORS(t *testing.T) {
	const allowed = "https://admin.queuetix.test"
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.Use(CORS([]string{allowed}))
	r.POST("/orders", func(c *gin.Context) { c.Status(http.StatusCreated) })

	tests := []struct {
		name        string
		method      string
		origin      string
		preflight   bool
		wantStatus  int
		wantAllowed string
	}{
		{"same origin request without Origin", http.MethodPost, "", false, http.StatusCreated, ""},
		{"allowed origin", http.MethodPost, allowed, false, http.StatusCreated, allowed},
		{"other origin gets no CORS headers", http.MethodPost, "https://evil.test", false, http.StatusCreated, ""},
		{"preflight from allowed origin", http.MethodOptions, allowed, true, http.StatusNoContent, allowed},
		{"preflight from other origin", http.MethodOptions, "https://evil.test", true, http.StatusForbidden, ""},
		{"plain OPTIONS is not a preflight", http.MethodOptions, allowed, false, http.StatusMethodNotAllowed, allowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/orders", nil)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.preflight {
				req.Header.Set("Access-Control-Request-Method", http.MethodPost)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tt.wantAllowed {
				t.Fatalf("Allow-Origin = %q, want %q", got, tt.wantAllowed)
			}
			if tt.wantAllowed != "" && rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
				t.Fatal("credentials not allowed")
			}
			if tt.preflight && tt.wantStatus == http.StatusNoContent && rec.Header().Get("Access-Control-Allow-Headers") == "" {
				t.Fatal("preflight without allowed headers")
			}
		})
	}
}
