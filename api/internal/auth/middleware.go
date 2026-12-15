package auth

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

const identityKey = "auth.identity"

var (
	errUnauthorized = apierr.New(http.StatusUnauthorized, "unauthorized", "login required")
	errForbidden    = apierr.New(http.StatusForbidden, "forbidden", "you do not have access to this resource")
)

type Identity struct {
	UserID string
	Role   string
}

func RequireUser(tokens *TokenIssuer) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(AccessCookie)
		if err != nil {
			apierr.Respond(c, errUnauthorized)
			return
		}
		claims, err := tokens.Verify(token)
		if err != nil {
			apierr.Respond(c, fmt.Errorf("%w: %w", errUnauthorized, err))
			return
		}
		c.Set(identityKey, Identity{UserID: claims.UserID, Role: claims.Role})
		c.Next()
	}
}

func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if CurrentUser(c).Role != RoleAdmin {
			apierr.Respond(c, errForbidden)
			return
		}
		c.Next()
	}
}

func CurrentUser(c *gin.Context) Identity {
	return c.MustGet(identityKey).(Identity)
}
