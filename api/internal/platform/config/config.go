package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

const (
	PaymentMidtrans = "midtrans"
	PaymentMock     = "mock"
)

const (
	minSecretLen       = 32
	defaultMetricsPort = 9091
)

type Config struct {
	AppEnv             string
	HTTPPort           int
	MetricsPort        int
	DatabaseURL        string
	RedisURL           string
	RedisPassword      string
	TrustedProxies     []string
	CORSOrigins        []string
	JWTSecret          string
	TicketSecret       string
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string
	MidtransServerKey  string
	MidtransClientKey  string
	MidtransSnapURL    string
	PaymentProvider    string
	MockPaymentKey     string
	PublicURL          string
}

func Load() (Config, error) {
	return load(os.LookupEnv)
}

func load(lookup func(string) (string, bool)) (Config, error) {
	r := reader{lookup: lookup}

	cfg := Config{
		AppEnv:         r.oneOf("APP_ENV", EnvDevelopment, EnvProduction),
		HTTPPort:       r.port("PORT", 8080),
		MetricsPort:    r.port("METRICS_PORT", defaultMetricsPort),
		DatabaseURL:    r.required("DATABASE_URL"),
		RedisURL:       r.required("REDIS_URL"),
		RedisPassword:  r.get("REDIS_PASSWORD"),
		TrustedProxies: r.prefixes("TRUSTED_PROXIES"),
		CORSOrigins:    r.origins("CORS_ALLOWED_ORIGINS"),
		JWTSecret:      r.secret("JWT_SECRET"),
		TicketSecret:   r.secret("TICKET_SECRET"),
	}

	if r.get("GOOGLE_CLIENT_ID") != "" || r.get("GOOGLE_CLIENT_SECRET") != "" {
		cfg.GoogleClientID = r.required("GOOGLE_CLIENT_ID")
		cfg.GoogleClientSecret = r.required("GOOGLE_CLIENT_SECRET")
		cfg.GoogleRedirectURL = r.required("GOOGLE_REDIRECT_URL")
	}
	if r.get("MIDTRANS_SERVER_KEY") != "" || r.get("MIDTRANS_CLIENT_KEY") != "" {
		cfg.MidtransServerKey = r.required("MIDTRANS_SERVER_KEY")
		cfg.MidtransClientKey = r.required("MIDTRANS_CLIENT_KEY")
		cfg.MidtransSnapURL = r.required("MIDTRANS_SNAP_URL")
		cfg.PublicURL = r.required("PUBLIC_URL")
	}
	if r.get("PAYMENT_PROVIDER") != "" {
		cfg.PaymentProvider = r.oneOf("PAYMENT_PROVIDER", PaymentMidtrans, PaymentMock)
	}
	if cfg.PaymentProvider == PaymentMock {
		cfg.MockPaymentKey = r.secret("MOCK_PAYMENT_KEY")
		cfg.PublicURL = r.required("PUBLIC_URL")
	}

	if len(r.errs) > 0 {
		return Config{}, &Error{Problems: r.errs}
	}
	return cfg, nil
}

type Worker struct {
	AppEnv        string
	MetricsPort   int
	DatabaseURL   string
	RedisURL      string
	RedisPassword string
	PublicURL     string
	TicketSecret  string
	SMTPAddr      string
	SMTPUsername  string
	SMTPPassword  string
	MailFrom      string
}

func LoadWorker() (Worker, error) {
	return loadWorker(os.LookupEnv)
}

func loadWorker(lookup func(string) (string, bool)) (Worker, error) {
	r := reader{lookup: lookup}
	cfg := Worker{
		AppEnv:        r.oneOf("APP_ENV", EnvDevelopment, EnvProduction),
		MetricsPort:   r.port("METRICS_PORT", defaultMetricsPort),
		DatabaseURL:   r.required("DATABASE_URL"),
		RedisURL:      r.required("REDIS_URL"),
		RedisPassword: r.get("REDIS_PASSWORD"),
		PublicURL:     r.required("PUBLIC_URL"),
		TicketSecret:  r.secret("TICKET_SECRET"),
		SMTPAddr:      r.required("SMTP_ADDR"),
		SMTPUsername:  r.get("SMTP_USERNAME"),
		SMTPPassword:  r.get("SMTP_PASSWORD"),
		MailFrom:      r.required("MAIL_FROM"),
	}
	if len(r.errs) > 0 {
		return Worker{}, &Error{Problems: r.errs}
	}
	return cfg, nil
}

type SeedEvents struct {
	DatabaseURL   string
	RedisURL      string
	RedisPassword string
}

func LoadSeedEvents() (SeedEvents, error) {
	r := reader{lookup: os.LookupEnv}
	cfg := SeedEvents{
		DatabaseURL:   r.required("DATABASE_URL"),
		RedisURL:      r.required("REDIS_URL"),
		RedisPassword: r.get("REDIS_PASSWORD"),
	}
	if len(r.errs) > 0 {
		return SeedEvents{}, &Error{Problems: r.errs}
	}
	return cfg, nil
}

type MockPay struct {
	DatabaseURL    string
	MockPaymentKey string
	WebhookURL     string
}

func LoadMockPay() (MockPay, error) {
	return loadMockPay(os.LookupEnv)
}

func loadMockPay(lookup func(string) (string, bool)) (MockPay, error) {
	r := reader{lookup: lookup}
	cfg := MockPay{
		DatabaseURL:    r.required("DATABASE_URL"),
		MockPaymentKey: r.secret("MOCK_PAYMENT_KEY"),
		WebhookURL:     r.get("WEBHOOK_URL"),
	}
	if cfg.WebhookURL == "" {
		cfg.WebhookURL = "http://api:8080/payments/webhook"
	}
	if len(r.errs) > 0 {
		return MockPay{}, &Error{Problems: r.errs}
	}
	return cfg, nil
}

type SeedUsers struct {
	DatabaseURL string
	JWTSecret   string
}

func LoadSeedUsers() (SeedUsers, error) {
	return loadSeedUsers(os.LookupEnv)
}

func loadSeedUsers(lookup func(string) (string, bool)) (SeedUsers, error) {
	r := reader{lookup: lookup}
	cfg := SeedUsers{
		DatabaseURL: r.required("DATABASE_URL"),
		JWTSecret:   r.secret("JWT_SECRET"),
	}
	if len(r.errs) > 0 {
		return SeedUsers{}, &Error{Problems: r.errs}
	}
	return cfg, nil
}

type SeedAdmin struct {
	DatabaseURL string
	Email       string
	Password    string
	Name        string
}

func LoadSeedAdmin() (SeedAdmin, error) {
	return loadSeedAdmin(os.LookupEnv)
}

func loadSeedAdmin(lookup func(string) (string, bool)) (SeedAdmin, error) {
	r := reader{lookup: lookup}
	cfg := SeedAdmin{
		DatabaseURL: r.required("DATABASE_URL"),
		Email:       r.required("ADMIN_EMAIL"),
		Password:    r.required("ADMIN_PASSWORD"),
		Name:        r.get("ADMIN_NAME"),
	}
	if cfg.Name == "" {
		cfg.Name = "Admin"
	}
	if len(r.errs) > 0 {
		return SeedAdmin{}, &Error{Problems: r.errs}
	}
	return cfg, nil
}

type Error struct {
	Problems []error
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString("invalid configuration:")
	for _, p := range e.Problems {
		b.WriteString("\n  - ")
		b.WriteString(p.Error())
	}
	return b.String()
}

func (e *Error) Unwrap() []error { return e.Problems }

type reader struct {
	lookup func(string) (string, bool)
	errs   []error
}

func (r *reader) get(key string) string {
	v, _ := r.lookup(key)
	return strings.TrimSpace(v)
}

func (r *reader) fail(format string, args ...any) {
	r.errs = append(r.errs, fmt.Errorf(format, args...))
}

func (r *reader) required(key string) string {
	v := r.get(key)
	if v == "" {
		r.fail("%s is required", key)
	}
	return v
}

func (r *reader) secret(key string) string {
	v := r.required(key)
	if v != "" && len(v) < minSecretLen {
		r.fail("%s is too short (at least %d characters)", key, minSecretLen)
	}
	return v
}

func (r *reader) oneOf(key string, allowed ...string) string {
	v := r.get(key)
	if v == "" {
		r.fail("%s is required (one of: %s)", key, strings.Join(allowed, ", "))
		return ""
	}
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	r.fail("%s=%q is invalid (one of: %s)", key, v, strings.Join(allowed, ", "))
	return ""
}

func (r *reader) prefixes(key string) []string {
	v := r.get(key)
	if v == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(v, ",") {
		part = strings.TrimSpace(part)
		if _, err := netip.ParsePrefix(part); err != nil {
			r.fail("%s: %q is invalid (must be a comma-separated list of CIDRs)", key, part)
			continue
		}
		out = append(out, part)
	}
	return out
}

func (r *reader) origins(key string) []string {
	v := r.get(key)
	if v == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(v, ",") {
		part = strings.TrimSpace(part)
		u, err := url.Parse(part)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil {
			r.fail("%s: %q is invalid (must be a comma-separated list of origins like https://example.com)", key, part)
			continue
		}
		out = append(out, part)
	}
	return out
}

func (r *reader) port(key string, def int) int {
	v := r.get(key)
	if v == "" {
		return def
	}
	p, err := strconv.Atoi(v)
	if err != nil || p < 1 || p > 65535 {
		r.fail("%s=%q is invalid (must be a port number 1-65535)", key, v)
		return 0
	}
	return p
}
