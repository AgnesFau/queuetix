package config

import (
	"reflect"
	"strings"
	"testing"
)

const (
	testDB     = "postgres://localhost/test"
	testRedis  = "redis://localhost:6379/0"
	testJWT    = "0123456789abcdef0123456789abcdef"
	testTicket = "fedcba9876543210fedcba9876543210"
)

func envFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		want     Config
		wantErrs []string
	}{
		{
			name: "defaults applied",
			env:  map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket},
			want: Config{AppEnv: EnvDevelopment, HTTPPort: 8080, MetricsPort: 9091, DatabaseURL: testDB, RedisURL: testRedis, JWTSecret: testJWT, TicketSecret: testTicket},
		},
		{
			name: "all set",
			env:  map[string]string{"APP_ENV": "production", "PORT": "9000", "METRICS_PORT": "9300", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "REDIS_PASSWORD": "secret"},
			want: Config{AppEnv: EnvProduction, HTTPPort: 9000, MetricsPort: 9300, DatabaseURL: testDB, RedisURL: testRedis, JWTSecret: testJWT, TicketSecret: testTicket, RedisPassword: "secret"},
		},
		{
			name: "whitespace trimmed",
			env:  map[string]string{"APP_ENV": " production ", "PORT": " 9000 ", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "REDIS_PASSWORD": " secret "},
			want: Config{AppEnv: EnvProduction, HTTPPort: 9000, MetricsPort: 9091, DatabaseURL: testDB, RedisURL: testRedis, JWTSecret: testJWT, TicketSecret: testTicket, RedisPassword: "secret"},
		},
		{
			name:     "APP_ENV missing",
			env:      map[string]string{"DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket},
			wantErrs: []string{"APP_ENV is required"},
		},
		{
			name:     "APP_ENV empty",
			env:      map[string]string{"APP_ENV": "  ", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket},
			wantErrs: []string{"APP_ENV is required"},
		},
		{
			name:     "APP_ENV unknown",
			env:      map[string]string{"APP_ENV": "staging", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket},
			wantErrs: []string{`APP_ENV="staging" is invalid`},
		},
		{
			name:     "PORT not a number",
			env:      map[string]string{"APP_ENV": "development", "PORT": "abc", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket},
			wantErrs: []string{`PORT="abc" is invalid`},
		},
		{
			name:     "PORT out of range",
			env:      map[string]string{"APP_ENV": "development", "PORT": "70000", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket},
			wantErrs: []string{`PORT="70000" is invalid`},
		},
		{
			name: "trusted proxies parsed",
			env:  map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "TRUSTED_PROXIES": "10.0.0.0/8, 172.16.0.0/12"},
			want: Config{AppEnv: EnvDevelopment, HTTPPort: 8080, MetricsPort: 9091, DatabaseURL: testDB, RedisURL: testRedis, JWTSecret: testJWT, TicketSecret: testTicket, TrustedProxies: []string{"10.0.0.0/8", "172.16.0.0/12"}},
		},
		{
			name: "cors origins parsed",
			env:  map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "CORS_ALLOWED_ORIGINS": "https://a.test, http://localhost:3000"},
			want: Config{AppEnv: EnvDevelopment, HTTPPort: 8080, MetricsPort: 9091, DatabaseURL: testDB, RedisURL: testRedis, JWTSecret: testJWT, TicketSecret: testTicket, CORSOrigins: []string{"https://a.test", "http://localhost:3000"}},
		},
		{
			name:     "cors origin with a path",
			env:      map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "CORS_ALLOWED_ORIGINS": "https://a.test/app"},
			wantErrs: []string{`CORS_ALLOWED_ORIGINS: "https://a.test/app" is invalid`},
		},
		{
			name:     "cors wildcard refused",
			env:      map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "CORS_ALLOWED_ORIGINS": "*"},
			wantErrs: []string{`CORS_ALLOWED_ORIGINS: "*" is invalid`},
		},
		{
			name:     "trusted proxies invalid",
			env:      map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "TRUSTED_PROXIES": "10.0.0.0/8,nginx"},
			wantErrs: []string{`TRUSTED_PROXIES: "nginx" is invalid`},
		},
		{
			name: "google configured",
			env:  map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "secret", "GOOGLE_REDIRECT_URL": "http://localhost/cb"},
			want: Config{AppEnv: EnvDevelopment, HTTPPort: 8080, MetricsPort: 9091, DatabaseURL: testDB, RedisURL: testRedis, JWTSecret: testJWT, TicketSecret: testTicket, GoogleClientID: "id", GoogleClientSecret: "secret", GoogleRedirectURL: "http://localhost/cb"},
		},
		{
			name:     "google half configured",
			env:      map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "GOOGLE_CLIENT_ID": "id"},
			wantErrs: []string{"GOOGLE_CLIENT_SECRET is required", "GOOGLE_REDIRECT_URL is required"},
		},
		{
			name: "midtrans configured",
			env:  map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "MIDTRANS_SERVER_KEY": "server", "MIDTRANS_CLIENT_KEY": "client", "MIDTRANS_SNAP_URL": "https://snap.test", "PUBLIC_URL": "https://shop.test"},
			want: Config{AppEnv: EnvDevelopment, HTTPPort: 8080, MetricsPort: 9091, DatabaseURL: testDB, RedisURL: testRedis, JWTSecret: testJWT, TicketSecret: testTicket, MidtransServerKey: "server", MidtransClientKey: "client", MidtransSnapURL: "https://snap.test", PublicURL: "https://shop.test"},
		},
		{
			name:     "midtrans half configured",
			env:      map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "MIDTRANS_SERVER_KEY": "server"},
			wantErrs: []string{"MIDTRANS_CLIENT_KEY is required", "MIDTRANS_SNAP_URL is required", "PUBLIC_URL is required"},
		},
		{
			name: "mock payments",
			env:  map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "PAYMENT_PROVIDER": "mock", "MOCK_PAYMENT_KEY": testTicket, "PUBLIC_URL": "https://shop.test"},
			want: Config{AppEnv: EnvDevelopment, HTTPPort: 8080, MetricsPort: 9091, DatabaseURL: testDB, RedisURL: testRedis, JWTSecret: testJWT, TicketSecret: testTicket, PaymentProvider: PaymentMock, MockPaymentKey: testTicket, PublicURL: "https://shop.test"},
		},
		{
			name:     "mock payments without a key",
			env:      map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "PAYMENT_PROVIDER": "mock", "MOCK_PAYMENT_KEY": "short"},
			wantErrs: []string{"MOCK_PAYMENT_KEY is too short", "PUBLIC_URL is required"},
		},
		{
			name:     "unknown payment provider",
			env:      map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": testJWT, "TICKET_SECRET": testTicket, "PAYMENT_PROVIDER": "paypal"},
			wantErrs: []string{`PAYMENT_PROVIDER="paypal" is invalid`},
		},
		{
			name:     "JWT_SECRET too short",
			env:      map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "JWT_SECRET": "short", "TICKET_SECRET": testTicket},
			wantErrs: []string{"JWT_SECRET is too short"},
		},
		{
			name:     "all errors reported together",
			env:      map[string]string{"PORT": "0"},
			wantErrs: []string{"APP_ENV is required", `PORT="0" is invalid`, "DATABASE_URL is required", "REDIS_URL is required", "JWT_SECRET is required", "TICKET_SECRET is required"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := load(envFrom(tt.env))

			if len(tt.wantErrs) > 0 {
				if err == nil {
					t.Fatalf("expected error, got nil (cfg=%+v)", got)
				}
				for _, s := range tt.wantErrs {
					if !strings.Contains(err.Error(), s) {
						t.Errorf("error %q does not contain %q", err, s)
					}
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadMockPay(t *testing.T) {
	got, err := loadMockPay(envFrom(map[string]string{"DATABASE_URL": testDB, "MOCK_PAYMENT_KEY": testTicket}))
	if err != nil {
		t.Fatal(err)
	}
	if want := (MockPay{DatabaseURL: testDB, MockPaymentKey: testTicket, WebhookURL: "http://api:8080/payments/webhook"}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if _, err := loadMockPay(envFrom(map[string]string{"DATABASE_URL": testDB})); err == nil || !strings.Contains(err.Error(), "MOCK_PAYMENT_KEY is required") {
		t.Fatalf("err = %v, want MOCK_PAYMENT_KEY is required", err)
	}
}

func TestLoadSeedUsers(t *testing.T) {
	got, err := loadSeedUsers(envFrom(map[string]string{"DATABASE_URL": testDB, "JWT_SECRET": testJWT}))
	if err != nil {
		t.Fatal(err)
	}
	if want := (SeedUsers{DatabaseURL: testDB, JWTSecret: testJWT}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if _, err := loadSeedUsers(envFrom(map[string]string{"DATABASE_URL": testDB, "JWT_SECRET": "short"})); err == nil || !strings.Contains(err.Error(), "JWT_SECRET is too short") {
		t.Fatalf("err = %v, want JWT_SECRET is too short", err)
	}
}

func TestLoadSeedAdmin(t *testing.T) {
	got, err := loadSeedAdmin(envFrom(map[string]string{"DATABASE_URL": testDB, "ADMIN_EMAIL": "a@x.test", "ADMIN_PASSWORD": "password1"}))
	if err != nil {
		t.Fatal(err)
	}
	if want := (SeedAdmin{DatabaseURL: testDB, Email: "a@x.test", Password: "password1", Name: "Admin"}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	_, err = loadSeedAdmin(envFrom(nil))
	if err == nil || !strings.Contains(err.Error(), "ADMIN_EMAIL is required") || !strings.Contains(err.Error(), "ADMIN_PASSWORD is required") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadWorker(t *testing.T) {
	got, err := loadWorker(envFrom(map[string]string{"APP_ENV": "production", "DATABASE_URL": testDB, "REDIS_URL": testRedis, "REDIS_PASSWORD": "secret", "PUBLIC_URL": "https://shop.test", "TICKET_SECRET": testJWT, "SMTP_ADDR": "mail:25", "MAIL_FROM": "a@x.test"}))
	if err != nil {
		t.Fatal(err)
	}
	want := Worker{
		AppEnv: EnvProduction, MetricsPort: 9091, DatabaseURL: testDB, RedisURL: testRedis, RedisPassword: "secret",
		PublicURL: "https://shop.test", TicketSecret: testJWT, SMTPAddr: "mail:25", MailFrom: "a@x.test",
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	_, err = loadWorker(envFrom(nil))
	for _, key := range []string{"APP_ENV", "DATABASE_URL", "REDIS_URL", "PUBLIC_URL", "TICKET_SECRET", "SMTP_ADDR", "MAIL_FROM"} {
		if err == nil || !strings.Contains(err.Error(), key+" is required") {
			t.Errorf("err = %v, want %s", err, key)
		}
	}
}
