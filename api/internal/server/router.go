// Package server wires HTTP routes for the API.
package server

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// NewRouter builds the Gin engine with all API routes registered.
func NewRouter() *gin.Engine {
	r := gin.New()

	r.GET("/healthz", healthz)

	return r
}

func healthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
