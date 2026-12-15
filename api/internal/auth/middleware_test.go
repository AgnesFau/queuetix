package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func accessCookie(t *testing.T, secret, role string, issuedAt time.Time) *http.Cookie {
	t.Helper()
	issuer := NewTokenIssuer(secret)
	issuer.now = func() time.Time { return issuedAt }
	token, err := issuer.Issue("user-1", role)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: AccessCookie, Value: token}
}

func serve(handlers []gin.HandlerFunc, cookie *http.Cookie) *httptest.ResponseRecorder {
	r := gin.New()
	r.GET("/", append(handlers, func(c *gin.Context) {
		id := CurrentUser(c)
		c.String(http.StatusOK, id.UserID+" "+id.Role)
	})...)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestRequireUser(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name       string
		cookie     *http.Cookie
		wantStatus int
		wantBody   string
	}{
		{"valid", accessCookie(t, testSecret, RoleUser, now), http.StatusOK, "user-1 user"},
		{"no cookie", nil, http.StatusUnauthorized, ""},
		{"garbage", &http.Cookie{Name: AccessCookie, Value: "x.y.z"}, http.StatusUnauthorized, ""},
		{"expired", accessCookie(t, testSecret, RoleUser, now.Add(-time.Hour)), http.StatusUnauthorized, ""},
		{"other secret", accessCookie(t, strings.Repeat("x", 32), RoleUser, now), http.StatusUnauthorized, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve([]gin.HandlerFunc{RequireUser(NewTokenIssuer(testSecret))}, tt.cookie)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusOK && rec.Body.String() != tt.wantBody {
				t.Fatalf("body = %q, want %q", rec.Body, tt.wantBody)
			}
			if tt.wantStatus == http.StatusUnauthorized && errorCode(rec) != "unauthorized" {
				t.Fatalf("body = %s", rec.Body)
			}
		})
	}
}

func TestRequireAdmin(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name       string
		cookie     *http.Cookie
		wantStatus int
	}{
		{"admin", accessCookie(t, testSecret, RoleAdmin, now), http.StatusOK},
		{"user", accessCookie(t, testSecret, RoleUser, now), http.StatusForbidden},
		{"unknown role", accessCookie(t, testSecret, "", now), http.StatusForbidden},
		{"anonymous", nil, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve([]gin.HandlerFunc{RequireUser(NewTokenIssuer(testSecret)), RequireAdmin()}, tt.cookie)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}
