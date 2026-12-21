package ratelimit

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

const checkTimeout = 500 * time.Millisecond

var errLimited = apierr.New(http.StatusTooManyRequests, "rate_limited", "too many requests, try again shortly")

type Rule struct {
	Limit  int
	Window time.Duration
}

type Rules map[string]Rule

type Limiter struct {
	rdb    *redis.Client
	rules  Rules
	userID func(c *gin.Context) string
}

func New(rdb *redis.Client, rules Rules, userID func(c *gin.Context) string) *Limiter {
	return &Limiter{rdb: rdb, rules: rules, userID: userID}
}

func RouteKey(method, route string) string { return method + " " + route }

func (l *Limiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		route := RouteKey(c.Request.Method, c.FullPath())
		rule, ok := l.rules[route]
		if !ok {
			return
		}
		key := "ratelimit:" + l.userID(c) + ":" + route + ":" + c.Param("event")
		allowed, retryAfter, err := l.allow(c.Request.Context(), key, rule)
		if err != nil {
			slog.WarnContext(c.Request.Context(), "rate limit check failed, request allowed", "err", err)
			return
		}
		if !allowed {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			apierr.Respond(c, errLimited)
		}
	}
}

func (l *Limiter) allow(ctx context.Context, key string, rule Rule) (bool, int, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	var count *redis.IntCmd
	var ttl *redis.DurationCmd
	_, err := l.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		count = p.Incr(ctx, key)
		p.ExpireNX(ctx, key, rule.Window)
		ttl = p.PTTL(ctx, key)
		return nil
	})
	if err != nil {
		return false, 0, fmt.Errorf("count requests: %w", err)
	}
	if count.Val() <= int64(rule.Limit) {
		return true, 0, nil
	}
	return false, max(1, int(math.Ceil(ttl.Val().Seconds()))), nil
}
