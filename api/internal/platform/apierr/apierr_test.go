package apierr

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

func TestRespond(t *testing.T) {
	conflict := New(http.StatusConflict, "sold_out", "tickets are sold out")

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{"api error", conflict, 409, `{"code":"sold_out","message":"tickets are sold out"}`},
		{"wrapped api error", fmt.Errorf("create order: %w", conflict), 409, `{"code":"sold_out","message":"tickets are sold out"}`},
		{"plain error hidden", errors.New("pq: connection refused"), 500, `{"code":"internal_error","message":"internal server error"}`},
		{"nil error", nil, 500, `{"code":"internal_error","message":"internal server error"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

			Respond(c, tt.err)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if rec.Body.String() != tt.wantBody {
				t.Fatalf("body = %s, want %s", rec.Body.String(), tt.wantBody)
			}
			if !c.IsAborted() {
				t.Fatal("context not aborted")
			}
			if len(c.Errors) != 1 {
				t.Fatalf("got %d context errors, want 1", len(c.Errors))
			}
			if tt.err != nil && !errors.Is(c.Errors.Last().Err, tt.err) {
				t.Fatalf("context error = %v, want %v", c.Errors.Last().Err, tt.err)
			}
		})
	}
}
