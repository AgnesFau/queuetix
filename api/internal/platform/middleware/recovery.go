package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

// Recovery turns a panic in a later handler into a 500 with the standard
// error body and logs the panic with its stack trace and request_id.
// Register it after RequestID and AccessLog so the 500 is access-logged.
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			// net/http uses this sentinel to abort a response on purpose.
			if rec == http.ErrAbortHandler {
				panic(rec)
			}

			log.ErrorContext(c.Request.Context(), "panic recovered",
				slog.String("panic", fmt.Sprint(rec)),
				slog.String("stack", string(debug.Stack())),
			)

			err := fmt.Errorf("panic: %v", rec)
			if c.Writer.Written() {
				// Headers are already sent; we can't replace the response.
				_ = c.Error(err)
				c.Abort()
				return
			}
			apierr.Respond(c, err)
		}()
		c.Next()
	}
}
