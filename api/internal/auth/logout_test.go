package auth

import (
	"net/http"
	"testing"
)

func TestLogout(t *testing.T) {
	api := newTestAPI(t)
	api.register(t, "a@x.test", "password1")
	_, refresh := api.login(t, "a@x.test", "password1")
	_, otherDevice := api.login(t, "a@x.test", "password1")

	for range 2 {
		rec := api.do(http.MethodPost, "/auth/logout", "", refresh)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("logout: %d %s", rec.Code, rec.Body)
		}
		for _, want := range []struct{ name, path string }{{AccessCookie, "/"}, {RefreshCookie, "/api/auth"}} {
			c := cookieByName(rec, want.name)
			if c == nil || c.MaxAge >= 0 || c.Value != "" || c.Path != want.path {
				t.Errorf("%s not cleared: %v", want.name, c)
			}
		}
	}

	if rec := api.do(http.MethodPost, "/auth/refresh", "", refresh); rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout: %d", rec.Code)
	}
	if rec := api.do(http.MethodPost, "/auth/refresh", "", otherDevice); rec.Code != http.StatusOK {
		t.Fatalf("other session was logged out too: %d", rec.Code)
	}
	if rec := api.do(http.MethodPost, "/auth/logout", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("logout without a session: %d", rec.Code)
	}
}
