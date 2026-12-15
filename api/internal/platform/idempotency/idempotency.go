package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
)

const (
	Header         = "Idempotency-Key"
	ReplayedHeader = "Idempotency-Replayed"

	processing    = "PROCESSING"
	processingTTL = time.Minute
	responseTTL   = 24 * time.Hour
	storeTimeout  = 3 * time.Second
	maxKeyLen     = 100
	contextKey    = "idempotency_key"
)

var (
	errKeyInvalid = apierr.Invalid("Idempotency-Key header must be 1 to 100 letters, digits, '-' or '_'")
	errInProgress = apierr.New(http.StatusConflict, "request_in_progress", "the same request is still being processed")
	errKeyReused  = apierr.New(http.StatusUnprocessableEntity, "idempotency_key_reused", "this Idempotency-Key was used for a different request")
)

type storedResponse struct {
	Fingerprint string `json:"fingerprint"`
	Status      int    `json:"status"`
	ContentType string `json:"content_type"`
	Body        []byte `json:"body"`
}

func Key(c *gin.Context) string {
	return c.GetString(contextKey)
}

func Middleware(rdb *redis.Client, userID func(c *gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader(Header)
		if !validKey(key) {
			apierr.Respond(c, errKeyInvalid)
			return
		}
		body, ok := request.Body(c)
		if !ok {
			return
		}
		ctx := c.Request.Context()
		redisKey := "idem:" + userID(c) + ":" + key
		fingerprint := fingerprintOf(c.Request, body)

		err := rdb.SetArgs(ctx, redisKey, processing, redis.SetArgs{Mode: "NX", TTL: processingTTL}).Err()
		if errors.Is(err, redis.Nil) {
			replay(c, rdb, redisKey, fingerprint)
			return
		}
		if err != nil {
			apierr.Respond(c, fmt.Errorf("lock idempotency key: %w", err))
			return
		}

		c.Set(contextKey, key)
		recorder := &recorder{ResponseWriter: c.Writer}
		c.Writer = recorder
		finished := false
		defer func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
			defer cancel()
			var err error
			if finished && recorder.Status() >= 200 && recorder.Status() < 300 {
				err = store(ctx, rdb, redisKey, storedResponse{
					Fingerprint: fingerprint,
					Status:      recorder.Status(),
					ContentType: recorder.Header().Get("Content-Type"),
					Body:        recorder.body.Bytes(),
				})
			} else {
				err = rdb.Del(ctx, redisKey).Err()
			}
			if err != nil {
				slog.ErrorContext(ctx, "finish idempotent request failed", "err", err)
			}
		}()
		c.Next()
		finished = true
	}
}

func store(ctx context.Context, rdb *redis.Client, redisKey string, response storedResponse) error {
	value, err := json.Marshal(response)
	if err != nil {
		return err
	}
	return rdb.Set(ctx, redisKey, value, responseTTL).Err()
}

func replay(c *gin.Context, rdb *redis.Client, redisKey, fingerprint string) {
	value, err := rdb.Get(c.Request.Context(), redisKey).Result()
	if errors.Is(err, redis.Nil) || value == processing {
		apierr.Respond(c, errInProgress)
		return
	}
	if err != nil {
		apierr.Respond(c, fmt.Errorf("read idempotent response: %w", err))
		return
	}
	var saved storedResponse
	if err := json.Unmarshal([]byte(value), &saved); err != nil {
		apierr.Respond(c, fmt.Errorf("decode idempotent response: %w", err))
		return
	}
	if saved.Fingerprint != fingerprint {
		apierr.Respond(c, errKeyReused)
		return
	}
	c.Header(ReplayedHeader, "true")
	c.Data(saved.Status, saved.ContentType, saved.Body)
	c.Abort()
}

func fingerprintOf(r *http.Request, body []byte) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s %s\n", r.Method, r.URL.Path)
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

func validKey(key string) bool {
	if key == "" || len(key) > maxKeyLen {
		return false
	}
	for _, r := range key {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

type recorder struct {
	gin.ResponseWriter
	body bytes.Buffer
}

func (r *recorder) Write(b []byte) (int, error) {
	r.body.Write(b)
	return r.ResponseWriter.Write(b)
}

func (r *recorder) WriteString(s string) (int, error) {
	r.body.WriteString(s)
	return r.ResponseWriter.WriteString(s)
}
