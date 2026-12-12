package server

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/middleware"
)

func NewRouter(log *slog.Logger) *gin.Engine {
	r := gin.New()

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
