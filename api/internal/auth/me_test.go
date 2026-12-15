package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestMe(t *testing.T) {
	api := newTestAPI(t)
	api.register(t, "a@x.test", "password1")
	access, _ := api.login(t, "a@x.test", "password1")

	rec := api.do(http.MethodGet, "/me", "", access)
	if rec.Code != http.StatusOK {
		t.Fatalf("me: %d %s", rec.Code, rec.Body)
	}
	var got userResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Email != "a@x.test" || got.Name != "Test" || got.Role != RoleUser || got.ID == "" {
		t.Fatalf("profile = %+v", got)
	}

	if rec := api.do(http.MethodGet, "/me", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", rec.Code)
	}

	if _, err := api.pool.Exec(context.Background(), `DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if rec := api.do(http.MethodGet, "/me", "", access); rec.Code != http.StatusUnauthorized {
		t.Fatalf("deleted user: %d", rec.Code)
	}
}
