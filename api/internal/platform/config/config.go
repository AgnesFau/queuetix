// Package config loads application configuration from environment variables.
// It is the only place that reads env vars; everything else receives a Config.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Environments accepted in APP_ENV.
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

// Config holds all runtime configuration for the API.
type Config struct {
	// AppEnv is "development" or "production" (APP_ENV, required).
	AppEnv string
	// HTTPPort is the port the API listens on (PORT, default 8080).
	HTTPPort int
}

// Load reads configuration from the process environment.
func Load() (Config, error) {
	return load(os.LookupEnv)
}

// load reads configuration using lookup, so tests can supply their own env.
// It reports every problem at once instead of stopping at the first one.
func load(lookup func(string) (string, bool)) (Config, error) {
	r := reader{lookup: lookup}

	cfg := Config{
		AppEnv:   r.oneOf("APP_ENV", EnvDevelopment, EnvProduction),
		HTTPPort: r.port("PORT", 8080),
	}

	if len(r.errs) > 0 {
		return Config{}, &Error{Problems: r.errs}
	}
	return cfg, nil
}

// Error lists every configuration problem found, one per line.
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

// Unwrap exposes the individual problems to errors.Is / errors.As.
func (e *Error) Unwrap() []error { return e.Problems }

// reader accumulates validation errors while reading env vars.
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

// oneOf reads a required var that must be one of allowed.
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

// port reads an optional TCP port, falling back to def when unset.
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
