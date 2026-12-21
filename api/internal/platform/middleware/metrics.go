package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/metrics"
)

const unmatchedRoute = "unmatched"

var knownMethods = map[string]bool{
	http.MethodGet: true, http.MethodHead: true, http.MethodPost: true, http.MethodPut: true,
	http.MethodPatch: true, http.MethodDelete: true, http.MethodOptions: true,
}

func Metrics(reg *metrics.Registry) gin.HandlerFunc {
	requests := reg.Counter("http_requests_total", "HTTP requests by method, route and status.", "method", "route", "status")
	duration := reg.Histogram("http_request_duration_seconds", "HTTP request latency in seconds by method and route.", metrics.DefaultBuckets, "method", "route")

	return func(c *gin.Context) {
		start := time.Now()
		defer func() {
			status := c.Writer.Status()
			v := recover()
			if v != nil {
				status = http.StatusInternalServerError
			}

			method := c.Request.Method
			if !knownMethods[method] {
				method = "OTHER"
			}
			route := c.FullPath()
			if route == "" {
				route = unmatchedRoute
			}
			requests.Inc(method, route, strconv.Itoa(status))
			duration.Observe(time.Since(start).Seconds(), method, route)

			if v != nil {
				panic(v)
			}
		}()
		c.Next()
	}
}
