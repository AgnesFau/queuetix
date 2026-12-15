package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

const healthTimeout = 2 * time.Second

type HealthCheck struct {
	Name  string
	Check func(ctx context.Context) error
}

func healthz(checks []HealthCheck) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), healthTimeout)
		defer cancel()

		errs := make([]error, len(checks))
		var wg sync.WaitGroup
		for i, check := range checks {
			wg.Go(func() { errs[i] = check.Check(ctx) })
		}
		wg.Wait()

		var down []string
		var causes []error
		for i, err := range errs {
			if err != nil {
				down = append(down, checks[i].Name)
				causes = append(causes, fmt.Errorf("%s: %w", checks[i].Name, err))
			}
		}
		if len(down) > 0 {
			public := apierr.New(http.StatusServiceUnavailable, apierr.CodeUnavailable, "unavailable: "+strings.Join(down, ", "))
			apierr.Respond(c, fmt.Errorf("%w: %w", public, errors.Join(causes...)))
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
}
