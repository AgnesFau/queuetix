package auth

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestSeedLoadTestUsers(t *testing.T) {
	api := newTestAPI(t)
	ctx := context.Background()
	repo := NewRepo(api.pool)
	tokens := NewTokenIssuer(testSecret)

	first, err := SeedLoadTestUsers(ctx, repo, tokens, 2500, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	again, err := SeedLoadTestUsers(ctx, repo, tokens, 2500, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if n := api.count(t, `SELECT count(*) FROM users WHERE email LIKE '%@`+LoadTestDomain+`'`); n != 2500 {
		t.Fatalf("users = %d, want 2500", n)
	}
	if n := api.count(t, `SELECT count(*) FROM users WHERE password_hash IS NOT NULL`); n != 0 {
		t.Fatalf("%d load test users have a password", n)
	}

	seen := map[string]bool{}
	for i, u := range first {
		if u.ID != again[i].ID || u.Email != LoadTestEmail(i+1) {
			t.Fatalf("user %d = %+v, then %+v", i, u, again[i])
		}
		if seen[u.ID] {
			t.Fatalf("duplicate id %s", u.ID)
		}
		seen[u.ID] = true
		claims, err := tokens.Verify(u.Token)
		if err != nil || claims.UserID != u.ID || claims.Role != RoleUser {
			t.Fatalf("token for %s: %+v, %v", u.Email, claims, err)
		}
		if life := time.Duration(claims.ExpiresAt-claims.IssuedAt) * time.Second; life != 2*time.Hour {
			t.Fatalf("token lifetime = %s, want 2h", life)
		}
	}

	rec := api.do(http.MethodGet, "/me", "", &http.Cookie{Name: AccessCookie, Value: first[0].Token})
	if rec.Code != http.StatusOK {
		t.Fatalf("token rejected by /me: %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(http.MethodPost, "/auth/login", `{"email":"`+first[0].Email+`","password":"anything-at-all"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("password login for a load test user: %d", rec.Code)
	}
}

func TestSeedLoadTestUsersRefuses(t *testing.T) {
	api := newTestAPI(t)
	ctx := context.Background()
	repo := NewRepo(api.pool)
	tokens := NewTokenIssuer(testSecret)

	if _, err := SeedAdmin(ctx, repo, RegisterInput{Email: LoadTestEmail(2), Password: "admin-password", Name: "Admin"}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		count int
		ttl   time.Duration
	}{
		{"no users", 0, time.Hour},
		{"too many users", MaxLoadTestUsers + 1, time.Hour},
		{"no lifetime", 10, 0},
		{"lifetime too long", 10, MaxLoadTestTokenTTL + time.Second},
		{"an admin has a load test email", 3, time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := SeedLoadTestUsers(ctx, repo, tokens, tt.count, tt.ttl); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
