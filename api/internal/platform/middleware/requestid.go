// Package middleware holds Gin middleware shared by all API routes.
package middleware

import (
	"crypto/rand"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/logger"
)

// RequestIDHeader is the header used to receive and return the request ID.
const RequestIDHeader = "X-Request-ID"

const maxRequestIDLen = 64

// RequestID assigns every request an ID, stores it in the request context
// (read it with logger.RequestID) and echoes it in the response header.
// A well-formed incoming X-Request-ID (e.g. set by Nginx) is reused;
// otherwise a new random ID is generated.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(RequestIDHeader)
		if !validRequestID(id) {
			id = rand.Text()
		}

		c.Request = c.Request.WithContext(logger.WithRequestID(c.Request.Context(), id))
		c.Header(RequestIDHeader, id)
		c.Next()
	}
}

// validRequestID accepts 1-64 chars of [A-Za-z0-9._-], so client-supplied
// values cannot bloat or pollute the logs.
func validRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLen {
		return false
	}
	for i := 0; i < len(id); i++ {
		switch ch := id[i]; {
		case ch >= 'a' && ch <= 'z', ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9',
			ch == '-', ch == '_', ch == '.':
		default:
			return false
		}
	}
	return true
}
