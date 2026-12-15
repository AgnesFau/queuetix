package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

type idClaims map[string]any

func validClaims(sub, email string) idClaims {
	return idClaims{
		"iss": "https://accounts.google.com", "aud": "client-1", "exp": time.Now().Add(time.Hour).Unix(),
		"sub": sub, "email": email, "email_verified": true, "name": "Ana Google",
	}
}

func (c idClaims) with(key string, value any) idClaims {
	out := idClaims{}
	for k, v := range c {
		out[k] = v
	}
	out[key] = value
	return out
}

type fakeGoogle struct {
	*testAPI
	mu     sync.Mutex
	claims idClaims
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	t.Helper()
	f := &fakeGoogle{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.PostFormValue("code") != "good-code" || r.PostFormValue("client_secret") != "secret-1" ||
			r.PostFormValue("redirect_uri") != testGoogle.RedirectURL || r.PostFormValue("code_verifier") == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		payload, _ := json.Marshal(f.claims)
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": "h." + b64(payload) + ".s"})
	}))
	t.Cleanup(srv.Close)
	cfg := testGoogle
	cfg.TokenURL = srv.URL
	f.testAPI = newTestAPIWithGoogle(t, cfg)
	return f
}

func (f *fakeGoogle) start(t *testing.T, next string) (*http.Cookie, string) {
	t.Helper()
	cookie := cookieByName(f.do(http.MethodGet, "/auth/google?next="+url.QueryEscape(next), ""), oauthCookie)
	attempt, ok := decodeOAuthAttempt(cookie.Value)
	if !ok {
		t.Fatal("bad oauth cookie")
	}
	return cookie, attempt.state
}

func (f *fakeGoogle) loginWithGoogle(t *testing.T, claims idClaims) *httptest.ResponseRecorder {
	t.Helper()
	f.mu.Lock()
	f.claims = claims
	f.mu.Unlock()
	cookie, state := f.start(t, "/events/a")
	return f.do(http.MethodGet, "/auth/google/callback?code=good-code&state="+state, "", cookie)
}

func wantLocation(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != want {
		t.Fatalf("got %d %q, want redirect to %q", rec.Code, rec.Header().Get("Location"), want)
	}
	loggedIn := cookieByName(rec, AccessCookie) != nil && cookieByName(rec, RefreshCookie) != nil
	if failed := len(want) >= 6 && want[:6] == "/login"; loggedIn == failed {
		t.Fatalf("session cookies present = %v for %q", loggedIn, want)
	}
}

func TestGoogleCallbackCreatesThenReusesUser(t *testing.T) {
	f := newFakeGoogle(t)

	wantLocation(t, f.loginWithGoogle(t, validClaims("g1", "Ana@Gmail.com")), "/events/a")
	wantLocation(t, f.loginWithGoogle(t, validClaims("g1", "renamed@gmail.com")), "/events/a")

	if n := f.count(t, `SELECT count(*) FROM users WHERE email = 'ana@gmail.com' AND google_sub = 'g1' AND name = 'Ana Google' AND password_hash IS NULL`); n != 1 {
		t.Fatalf("google user rows = %d, want 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM users`); n != 1 {
		t.Fatalf("users = %d, want 1", n)
	}
}

func TestGoogleLinkLocksOutPreRegisteredAttacker(t *testing.T) {
	f := newFakeGoogle(t)
	f.register(t, "victim@gmail.com", "attacker-pass")
	_, attackerRefresh := f.login(t, "victim@gmail.com", "attacker-pass")

	rec := f.loginWithGoogle(t, validClaims("g1", "victim@gmail.com"))
	wantLocation(t, rec, "/events/a")

	if n := f.count(t, `SELECT count(*) FROM users WHERE google_sub = 'g1' AND password_hash IS NULL`); n != 1 {
		t.Fatal("account was not linked or the password was kept")
	}
	login := f.do(http.MethodPost, "/auth/login", `{"email":"victim@gmail.com","password":"attacker-pass"}`)
	if login.Code != http.StatusUnauthorized {
		t.Fatalf("old password still works: %d", login.Code)
	}
	if r := f.do(http.MethodPost, "/auth/refresh", "", attackerRefresh); r.Code != http.StatusUnauthorized {
		t.Fatalf("attacker session survived: %d", r.Code)
	}
	if r := f.do(http.MethodPost, "/auth/refresh", "", cookieByName(rec, RefreshCookie)); r.Code != http.StatusOK {
		t.Fatalf("owner session rejected: %d", r.Code)
	}
}

func TestGoogleCallbackRejected(t *testing.T) {
	ok := validClaims("g9", "a@x.test")
	tests := []struct {
		name   string
		claims idClaims
		want   string
	}{
		{"unverified email", ok.with("email_verified", false), "/login?error=google_email_unverified"},
		{"email linked to another google account", ok.with("email", "linked@x.test"), "/login?error=google_account_conflict"},
		{"wrong audience", ok.with("aud", "client-2"), "/login?error=google_failed"},
		{"wrong issuer", ok.with("iss", "https://evil.test"), "/login?error=google_failed"},
		{"expired", ok.with("exp", time.Now().Add(-time.Minute).Unix()), "/login?error=google_failed"},
		{"no subject", ok.with("sub", ""), "/login?error=google_failed"},
		{"no email", ok.with("email", ""), "/login?error=google_failed"},
	}
	f := newFakeGoogle(t)
	f.register(t, "a@x.test", "password1")
	if _, err := f.pool.Exec(context.Background(), `INSERT INTO users (email, name, google_sub) VALUES ('linked@x.test', 'L', 'g-other')`); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantLocation(t, f.loginWithGoogle(t, tt.claims), tt.want)
		})
	}
	f.login(t, "a@x.test", "password1")
	if n := f.count(t, `SELECT count(*) FROM users`); n != 2 {
		t.Fatalf("users = %d, want 2", n)
	}
}

func TestGoogleCallbackStateChecks(t *testing.T) {
	f := newFakeGoogle(t)
	f.claims = validClaims("g1", "a@x.test")
	cookie, state := f.start(t, "/")

	tests := []struct {
		name    string
		query   string
		cookies []*http.Cookie
		want    string
	}{
		{"no cookie", "code=good-code&state=" + state, nil, "/login?error=google_state"},
		{"wrong state", "code=good-code&state=other", []*http.Cookie{cookie}, "/login?error=google_state"},
		{"missing state", "code=good-code", []*http.Cookie{cookie}, "/login?error=google_state"},
		{"user cancelled", "error=access_denied&state=" + state, []*http.Cookie{cookie}, "/login?error=google_denied"},
		{"rejected code", "code=bad-code&state=" + state, []*http.Cookie{cookie}, "/login?error=google_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantLocation(t, f.do(http.MethodGet, "/auth/google/callback?"+tt.query, "", tt.cookies...), tt.want)
		})
	}
	if n := f.count(t, `SELECT count(*) FROM users`); n != 0 {
		t.Fatalf("users = %d, want 0", n)
	}
}

func TestGoogleConcurrentFirstLogin(t *testing.T) {
	for _, preRegistered := range []bool{false, true} {
		f := newFakeGoogle(t)
		if preRegistered {
			f.register(t, "a@x.test", "password1")
		}
		f.claims = validClaims("g1", "a@x.test")
		cookie, state := f.start(t, "/")

		const n = 10
		locations := make([]string, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				locations[i] = f.do(http.MethodGet, "/auth/google/callback?code=good-code&state="+state, "", cookie).Header().Get("Location")
			})
		}
		wg.Wait()

		for _, loc := range locations {
			if loc != "/" {
				t.Errorf("preRegistered=%v: redirected to %q", preRegistered, loc)
			}
		}
		if n := f.count(t, `SELECT count(*) FROM users`); n != 1 {
			t.Errorf("preRegistered=%v: users = %d, want 1", preRegistered, n)
		}
	}
}
