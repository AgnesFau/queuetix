package config

import (
	"strings"
	"testing"
)

const testDB = "postgres://localhost/test"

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
			env:  map[string]string{"APP_ENV": "development", "DATABASE_URL": testDB},
			want: Config{AppEnv: EnvDevelopment, HTTPPort: 8080, DatabaseURL: testDB},
		},
		{
			name: "all set",
			env:  map[string]string{"APP_ENV": "production", "PORT": "9000", "DATABASE_URL": testDB},
			want: Config{AppEnv: EnvProduction, HTTPPort: 9000, DatabaseURL: testDB},
		},
		{
			name: "whitespace trimmed",
			env:  map[string]string{"APP_ENV": " production ", "PORT": " 9000 ", "DATABASE_URL": testDB},
			want: Config{AppEnv: EnvProduction, HTTPPort: 9000, DatabaseURL: testDB},
		},
		{
			name:     "APP_ENV missing",
			env:      map[string]string{"DATABASE_URL": testDB},
			wantErrs: []string{"APP_ENV is required"},
		},
		{
			name:     "APP_ENV empty",
			env:      map[string]string{"APP_ENV": "  ", "DATABASE_URL": testDB},
			wantErrs: []string{"APP_ENV is required"},
		},
		{
			name:     "APP_ENV unknown",
			env:      map[string]string{"APP_ENV": "staging", "DATABASE_URL": testDB},
			wantErrs: []string{`APP_ENV="staging" is invalid`},
		},
		{
			name:     "PORT not a number",
			env:      map[string]string{"APP_ENV": "development", "PORT": "abc", "DATABASE_URL": testDB},
			wantErrs: []string{`PORT="abc" is invalid`},
		},
		{
			name:     "PORT out of range",
			env:      map[string]string{"APP_ENV": "development", "PORT": "70000", "DATABASE_URL": testDB},
			wantErrs: []string{`PORT="70000" is invalid`},
		},
		{
			name:     "all errors reported together",
			env:      map[string]string{"PORT": "0"},
			wantErrs: []string{"APP_ENV is required", `PORT="0" is invalid`, "DATABASE_URL is required"},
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
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
