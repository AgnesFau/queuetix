// Package server wires HTTP routes for the API.
package server

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/middleware"
)

// NewRouter builds the Gin engine with all API routes registered.
// Every request gets a request ID and one JSON access log line on log;
// panics become 500s, and every error uses the standard {code, message} body.
func NewRouter(log *slog.Logger) *gin.Engine {
	r := gin.New()
	// Don't trust X-Forwarded-For from anyone until Nginx is in front (T0.16),
	// so client_ip can't be spoofed by clients.
	_ = r.SetTrustedProxies(nil)
	r.HandleMethodNotAllowed = true

	r.Use(middleware.RequestID(), middleware.AccessLog(log), middleware.Recovery(log))

	r.NoRoute(func(c *gin.Context) {
		apierr.Respond(c, apierr.New(http.StatusNotFound, apierr.CodeNotFound, "route not found"))
	})
	r.NoMethod(func(c *gin.Context) {
		apierr.Respond(c, apierr.New(http.StatusMethodNotAllowed, apierr.CodeMethodNotAllowed, "method not allowed"))
	})

	r.GET("/healthz", healthz)

	return r
}

func healthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
