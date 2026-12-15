package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func cookieByName(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (a *testAPI) login(t *testing.T, email, password string) (access, refresh *http.Cookie) {
	t.Helper()
	rec := a.do(http.MethodPost, "/auth/login", `{"email":"`+email+`","password":"`+password+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	access, refresh = cookieByName(rec, AccessCookie), cookieByName(rec, RefreshCookie)
	if access == nil || refresh == nil {
		t.Fatalf("missing session cookies: %v", rec.Header())
	}
	return access, refresh
}

func TestLoginSetsCookies(t *testing.T) {
	api := newTestAPI(t)
	api.register(t, "a@x.test", "password1")

	access, refresh := api.login(t, " A@x.test ", "password1")

	for _, c := range []*http.Cookie{access, refresh} {
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.MaxAge <= 0 {
			t.Errorf("cookie flags wrong: %s", c)
		}
	}
	if access.Path != "/" || refresh.Path != "/api/auth" {
		t.Errorf("paths = %q, %q", access.Path, refresh.Path)
	}
	if _, err := NewTokenIssuer(testSecret).Verify(access.Value); err != nil {
		t.Errorf("access token: %v", err)
	}
	if n := api.count(t, `SELECT count(*) FROM refresh_tokens WHERE token_hash = $1`, hashRefreshToken(refresh.Value)); n != 1 {
		t.Errorf("stored hashes = %d, want 1", n)
	}
	if n := api.count(t, `SELECT count(*) FROM refresh_tokens WHERE token_hash = $1`, refresh.Value); n != 0 {
		t.Error("refresh token is stored in plain text")
	}
}

func TestLoginRejected(t *testing.T) {
	api := newTestAPI(t)
	api.register(t, "a@x.test", "password1")
	if _, err := api.pool.Exec(context.Background(), `INSERT INTO users (email, name, google_sub) VALUES ('g@x.test', 'G', 'g1')`); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		body     string
		wantCode int
		wantErr  string
	}{
		{"wrong password", `{"email":"a@x.test","password":"password2"}`, http.StatusUnauthorized, "invalid_credentials"},
		{"unknown email", `{"email":"b@x.test","password":"password1"}`, http.StatusUnauthorized, "invalid_credentials"},
		{"malformed email", `{"email":"nope","password":"password1"}`, http.StatusUnauthorized, "invalid_credentials"},
		{"google-only account", `{"email":"g@x.test","password":"password1"}`, http.StatusUnauthorized, "invalid_credentials"},
		{"empty password on google-only account", `{"email":"g@x.test","password":""}`, http.StatusUnauthorized, "invalid_credentials"},
		{"not JSON", `nope`, http.StatusBadRequest, "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := api.do(http.MethodPost, "/auth/login", tt.body)
			if rec.Code != tt.wantCode || errorCode(rec) != tt.wantErr {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
			if len(rec.Result().Cookies()) != 0 {
				t.Fatal("cookies set on a rejected login")
			}
		})
	}
}

func TestPasswordSessionNeedsCurrentHash(t *testing.T) {
	api := newTestAPI(t)
	api.register(t, "a@x.test", "password1")
	repo := NewRepo(api.pool)
	user, err := repo.UserByEmail(context.Background(), "a@x.test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := api.pool.Exec(context.Background(), `UPDATE users SET password_hash = NULL`); err != nil {
		t.Fatal(err)
	}

	err = repo.CreatePasswordSession(context.Background(), user.ID, *user.PasswordHash, "h", time.Now().Add(time.Hour))

	if !errors.Is(err, errUserChanged) {
		t.Fatalf("err = %v, want errUserChanged", err)
	}
}
