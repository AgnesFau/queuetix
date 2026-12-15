package auth

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	AccessCookie  = "access_token"
	RefreshCookie = "refresh_token"

	accessCookiePath  = "/"
	refreshCookiePath = "/api/auth"
)

func setSessionCookies(c *gin.Context, s Session) {
	setCookie(c, AccessCookie, s.AccessToken, accessCookiePath, AccessTokenTTL)
	setCookie(c, RefreshCookie, s.RefreshToken, refreshCookiePath, RefreshTokenTTL)
}

func clearSessionCookies(c *gin.Context) {
	setCookie(c, AccessCookie, "", accessCookiePath, -time.Second)
	setCookie(c, RefreshCookie, "", refreshCookiePath, -time.Second)
}

func setCookie(c *gin.Context, name, value, path string, ttl time.Duration) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}
