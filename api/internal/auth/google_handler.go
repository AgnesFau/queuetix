package auth

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
)

const (
	oauthCookie     = "google_oauth"
	oauthCookiePath = "/api/auth/google"
	oauthTTL        = 10 * time.Minute
	maxNextLen      = 512
)

type oauthAttempt struct {
	state    string
	verifier string
	next     string
}

func (a oauthAttempt) encode() string {
	return a.state + "." + a.verifier + "." + b64([]byte(a.next))
}

func decodeOAuthAttempt(s string) (oauthAttempt, bool) {
	parts := strings.Split(s, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" {
		return oauthAttempt{}, false
	}
	next, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return oauthAttempt{}, false
	}
	return oauthAttempt{state: parts[0], verifier: parts[1], next: safeNext(string(next))}, true
}

func (h *Handler) googleRedirect(c *gin.Context) {
	if h.google == nil {
		redirectToLogin(c, "google_unavailable")
		return
	}
	attempt := oauthAttempt{state: randomToken(), verifier: randomToken(), next: safeNext(c.Query("next"))}
	setCookie(c, oauthCookie, attempt.encode(), oauthCookiePath, oauthTTL)
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, h.google.consentURL(attempt.state, attempt.verifier))
}

func redirectToLogin(c *gin.Context, code string) {
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, "/login?error="+url.QueryEscape(code))
}

func safeNext(next string) string {
	if len(next) > maxNextLen || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") ||
		strings.ContainsRune(next, '\\') || strings.ContainsFunc(next, unicode.IsControl) {
		return "/"
	}
	return next
}
