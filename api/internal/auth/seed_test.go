package auth

import (
	"context"
	"net/http"
	"testing"
)

func TestSeedAdmin(t *testing.T) {
	api := newTestAPI(t)
	ctx := context.Background()
	repo := NewRepo(api.pool)
	api.register(t, "boss@x.test", "squatter-pass")
	_, squatter := api.login(t, "boss@x.test", "squatter-pass")

	for range 2 {
		user, err := SeedAdmin(ctx, repo, RegisterInput{Email: "Boss@x.test", Password: "admin-password", Name: "Admin"})
		if err != nil {
			t.Fatal(err)
		}
		if user.Role != RoleAdmin {
			t.Fatalf("role = %q", user.Role)
		}
	}

	access, _ := api.login(t, "boss@x.test", "admin-password")
	claims, err := NewTokenIssuer(testSecret).Verify(access.Value)
	if err != nil || claims.Role != RoleAdmin {
		t.Fatalf("claims = %+v, %v", claims, err)
	}
	if rec := api.do(http.MethodPost, "/auth/login", `{"email":"boss@x.test","password":"squatter-pass"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old password still works: %d", rec.Code)
	}
	if rec := api.do(http.MethodPost, "/auth/refresh", "", squatter); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old session became admin: %d", rec.Code)
	}
	if n := api.count(t, `SELECT count(*) FROM users`); n != 1 {
		t.Fatalf("users = %d, want 1", n)
	}

	if _, err := SeedAdmin(ctx, repo, RegisterInput{Email: "boss@x.test", Password: "short", Name: "Admin"}); err == nil {
		t.Fatal("weak admin password accepted")
	}
}
