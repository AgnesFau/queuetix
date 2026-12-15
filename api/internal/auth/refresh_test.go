package auth

import (
	"context"
	"net/http"
	"sync"
	"testing"
)

func TestRefreshRotates(t *testing.T) {
	api := newTestAPI(t)
	api.register(t, "a@x.test", "password1")
	_, first := api.login(t, "a@x.test", "password1")

	rec := api.do(http.MethodPost, "/auth/refresh", "", first)
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body)
	}
	second := cookieByName(rec, RefreshCookie)
	if second == nil || second.Value == first.Value || cookieByName(rec, AccessCookie) == nil {
		t.Fatalf("new cookies missing: %v", rec.Header())
	}

	if rec := api.do(http.MethodPost, "/auth/refresh", "", first); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old token reused: %d", rec.Code)
	}
	if rec := api.do(http.MethodPost, "/auth/refresh", "", second); rec.Code != http.StatusOK {
		t.Fatalf("new token rejected: %d %s", rec.Code, rec.Body)
	}
}

func TestRefreshRejected(t *testing.T) {
	api := newTestAPI(t)
	api.register(t, "a@x.test", "password1")
	_, expired := api.login(t, "a@x.test", "password1")
	if _, err := api.pool.Exec(context.Background(), `UPDATE refresh_tokens SET expires_at = now()`); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		cookies []*http.Cookie
	}{
		{"no cookie", nil},
		{"unknown token", []*http.Cookie{{Name: RefreshCookie, Value: "nope"}}},
		{"expired token", []*http.Cookie{expired}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := api.do(http.MethodPost, "/auth/refresh", "", tt.cookies...)
			if rec.Code != http.StatusUnauthorized || errorCode(rec) != "unauthorized" {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestRefreshConcurrentSameToken(t *testing.T) {
	api := newTestAPI(t)
	api.register(t, "a@x.test", "password1")
	_, refresh := api.login(t, "a@x.test", "password1")

	const n = 20
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { codes[i] = api.do(http.MethodPost, "/auth/refresh", "", refresh).Code })
	}
	wg.Wait()

	ok := 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			ok++
		case http.StatusUnauthorized:
		default:
			t.Errorf("unexpected status %d", code)
		}
	}
	if ok != 1 {
		t.Fatalf("successful refreshes = %d, want 1", ok)
	}
	if active := api.count(t, `SELECT count(*) FROM refresh_tokens WHERE revoked_at IS NULL`); active != 1 {
		t.Fatalf("active tokens = %d, want 1", active)
	}
}
