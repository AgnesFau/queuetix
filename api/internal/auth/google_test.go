package auth

import (
	"crypto/sha256"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestGoogleRedirect(t *testing.T) {
	api := newTestAPI(t)

	rec := api.do(http.MethodGet, "/auth/google?next=/events/a", "")

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d", rec.Code)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	q := loc.Query()
	cookie := cookieByName(rec, oauthCookie)
	if cookie == nil || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/api/auth/google" {
		t.Fatalf("state cookie = %v", cookie)
	}
	attempt, ok := decodeOAuthAttempt(cookie.Value)
	if !ok || attempt.next != "/events/a" {
		t.Fatalf("attempt = %+v, %v", attempt, ok)
	}
	challenge := sha256.Sum256([]byte(attempt.verifier))
	want := map[string]string{
		"client_id":             "client-1",
		"redirect_uri":          "http://localhost:8000/api/auth/google/callback",
		"response_type":         "code",
		"state":                 attempt.state,
		"code_challenge":        b64(challenge[:]),
		"code_challenge_method": "S256",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if strings.Contains(loc.String(), attempt.verifier) || strings.Contains(loc.String(), "secret-1") {
		t.Error("redirect URL leaks a secret")
	}

	again := cookieByName(api.do(http.MethodGet, "/auth/google", ""), oauthCookie)
	if again.Value == cookie.Value {
		t.Error("state is reused between attempts")
	}
}

func TestGoogleNotConfigured(t *testing.T) {
	api := newTestAPIWithGoogle(t, GoogleConfig{})
	rec := api.do(http.MethodGet, "/auth/google", "")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login?error=google_unavailable" {
		t.Fatalf("got %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestSafeNext(t *testing.T) {
	tests := map[string]string{
		"/events/a?x=1":                  "/events/a?x=1",
		"":                               "/",
		"events":                         "/",
		"https://evil.test":              "/",
		"//evil.test":                    "/",
		"/\\evil.test":                   "/",
		"/\t/evil.test":                  "/",
		"/" + strings.Repeat("a", 10000): "/",
	}
	for in, want := range tests {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%.30q) = %q, want %q", in, got, want)
		}
	}
}
