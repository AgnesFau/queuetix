package server

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/middleware"
)

func NewRouter(log *slog.Logger, trustedProxies []string, checks ...HealthCheck) (*gin.Engine, error) {
	r := gin.New()

	if err := r.SetTrustedProxies(trustedProxies); err != nil {
		return nil, fmt.Errorf("set trusted proxies: %w", err)
	}
	r.HandleMethodNotAllowed = true

	r.Use(middleware.RequestID(), middleware.AccessLog(log), middleware.Recovery(log), middleware.SecurityHeaders())

	r.NoRoute(func(c *gin.Context) {
		apierr.Respond(c, apierr.New(http.StatusNotFound, apierr.CodeNotFound, "route not found"))
	})
	r.NoMethod(func(c *gin.Context) {
		apierr.Respond(c, apierr.New(http.StatusMethodNotAllowed, apierr.CodeMethodNotAllowed, "method not allowed"))
	})

	r.GET("/healthz", healthz(checks))

	return r, nil
}
