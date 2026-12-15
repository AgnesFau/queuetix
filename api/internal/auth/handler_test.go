package auth

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgnesFau/queuetix/api/internal/platform/request"
	"github.com/AgnesFau/queuetix/api/internal/platform/testdb"
	"github.com/AgnesFau/queuetix/api/internal/server"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

type testAPI struct {
	pool   *pgxpool.Pool
	router *gin.Engine
}

var testGoogle = GoogleConfig{
	ClientID:     "client-1",
	ClientSecret: "secret-1",
	RedirectURL:  "http://localhost:8000/api/auth/google/callback",
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	return newTestAPIWithGoogle(t, testGoogle)
}

func newTestAPIWithGoogle(t *testing.T, google GoogleConfig) *testAPI {
	t.Helper()
	pool := testdb.New(t)
	router, err := server.NewRouter(slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(NewRepo(pool), NewTokenIssuer(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	NewHandler(svc, NewGoogle(google)).Routes(router)
	return &testAPI{pool: pool, router: router}
}

func (a *testAPI) do(method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func (a *testAPI) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := a.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (a *testAPI) register(t *testing.T, email, password string) {
	t.Helper()
	rec := a.do(http.MethodPost, "/auth/register", `{"email":"`+email+`","password":"`+password+`","name":"Test"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", rec.Code, rec.Body)
	}
}

func errorCode(rec *httptest.ResponseRecorder) string {
	var body struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return body.Code
}

func TestRegister(t *testing.T) {
	api := newTestAPI(t)

	rec := api.do(http.MethodPost, "/auth/register", `{"email":" Ana@Example.com ","password":"password1","name":" Ana ","role":"admin"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var got userResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID == "" || got.Email != "ana@example.com" || got.Name != "Ana" || got.Role != RoleUser {
		t.Fatalf("user = %+v", got)
	}
	if strings.Contains(rec.Body.String(), "$2") {
		t.Fatalf("response leaks the password hash: %s", rec.Body)
	}
	if n := api.count(t, `SELECT count(*) FROM users WHERE password_hash LIKE '$2%' AND password_hash NOT LIKE '%password1%'`); n != 1 {
		t.Fatalf("hashed users = %d, want 1", n)
	}

	dup := api.do(http.MethodPost, "/auth/register", `{"email":"ANA@example.com","password":"password2","name":"Other"}`)
	if dup.Code != http.StatusConflict || errorCode(dup) != "email_taken" {
		t.Fatalf("duplicate = %d %s", dup.Code, dup.Body)
	}
}

func TestRegisterValidation(t *testing.T) {
	api := newTestAPI(t)
	tests := []struct {
		name string
		body string
	}{
		{"not JSON", `nope`},
		{"empty object", `{}`},
		{"bad email", `{"email":"ana","password":"password1","name":"Ana"}`},
		{"email with display name", `{"email":"Ana <a@x.test>","password":"password1","name":"Ana"}`},
		{"non-ASCII email", `{"email":"İ@x.test","password":"password1","name":"Ana"}`},
		{"email too long", `{"email":"` + strings.Repeat("a", 250) + `@x.test","password":"password1","name":"Ana"}`},
		{"short password", `{"email":"a@x.test","password":"1234567","name":"Ana"}`},
		{"password over bcrypt limit", `{"email":"a@x.test","password":"` + strings.Repeat("a", 73) + `","name":"Ana"}`},
		{"blank name", `{"email":"a@x.test","password":"password1","name":"  "}`},
		{"control character in name", `{"email":"a@x.test","password":"password1","name":"A\u0000"}`},
		{"body too large", `{"email":"a@x.test","password":"password1","name":"` + strings.Repeat("a", request.MaxBodyBytes) + `"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := api.do(http.MethodPost, "/auth/register", tt.body)
			if rec.Code != http.StatusBadRequest || errorCode(rec) != "invalid_request" {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
		})
	}
	if n := api.count(t, `SELECT count(*) FROM users`); n != 0 {
		t.Fatalf("users = %d, want 0", n)
	}
}

func TestRegisterConcurrentSameEmail(t *testing.T) {
	api := newTestAPI(t)
	const n = 10
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			codes[i] = api.do(http.MethodPost, "/auth/register", `{"email":"a@x.test","password":"password1","name":"Ana"}`).Code
		})
	}
	wg.Wait()

	created := 0
	for _, code := range codes {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
		default:
			t.Errorf("unexpected status %d", code)
		}
	}
	if created != 1 {
		t.Fatalf("created = %d, want 1", created)
	}
}
