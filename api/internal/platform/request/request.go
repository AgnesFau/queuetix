package request

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

const MaxBodyBytes = 16 << 10

func BindJSON(c *gin.Context, dst any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxBodyBytes)
	if err := c.ShouldBindJSON(dst); err != nil {
		apierr.Respond(c, apierr.Invalid("request body is not valid JSON"))
		return false
	}
	return true
}

func Body(c *gin.Context) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, MaxBodyBytes))
	if err != nil {
		apierr.Respond(c, apierr.Invalid("request body cannot be read"))
		return nil, false
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(body))
	return body, true
}

func CleanText(raw string, maxRunes int) (string, bool) {
	s := strings.TrimSpace(raw)
	ok := s != "" && utf8.RuneCountInString(s) <= maxRunes && !strings.ContainsFunc(s, unicode.IsControl)
	return s, ok
}
