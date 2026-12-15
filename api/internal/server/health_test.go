package server

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthzChecks(t *testing.T) {
	up := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("dial 10.0.0.1 refused") }

	tests := []struct {
		name       string
		checks     []HealthCheck
		wantStatus int
		wantBody   string
	}{
		{"all up", []HealthCheck{{"a", up}, {"b", up}}, http.StatusOK, `{"status":"ok"}`},
		{"one down", []HealthCheck{{"a", up}, {"b", down}}, http.StatusServiceUnavailable, `{"code":"unavailable","message":"unavailable: b"}`},
		{"all down", []HealthCheck{{"a", down}, {"b", down}}, http.StatusServiceUnavailable, `{"code":"unavailable","message":"unavailable: a, b"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			router := newTestRouter(t, slog.New(slog.NewJSONHandler(&logs, nil)), nil, tt.checks...)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if rec.Body.String() != tt.wantBody {
				t.Fatalf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
			if tt.wantStatus != http.StatusOK && !strings.Contains(logs.String(), "dial 10.0.0.1 refused") {
				t.Fatalf("log does not contain the cause: %s", logs.String())
			}
		})
	}
}
