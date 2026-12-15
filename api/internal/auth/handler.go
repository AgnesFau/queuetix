package auth

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

const maxBodyBytes = 16 << 10

type Handler struct {
	svc    *Service
	google *Google
}

func NewHandler(svc *Service, google *Google) *Handler {
	return &Handler{svc: svc, google: google}
}

func (h *Handler) Routes(r gin.IRouter) {
	r.POST("/auth/register", h.register)
	r.POST("/auth/login", h.login)
	r.POST("/auth/refresh", h.refresh)
	r.POST("/auth/logout", h.logout)
	r.GET("/auth/google", h.googleRedirect)
	r.GET("/auth/google/callback", h.googleCallback)
	r.GET("/me", RequireUser(h.svc.tokens), h.me)
}

type userResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
	Role  string `json:"role"`
}

func toResponse(u User) userResponse {
	return userResponse{ID: u.ID, Email: u.Email, Name: u.Name, Role: u.Role}
}

func (h *Handler) register(c *gin.Context) {
	var in RegisterInput
	if !bindJSON(c, &in) {
		return
	}
	user, err := h.svc.Register(c.Request.Context(), in)
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusCreated, toResponse(user))
}

func (h *Handler) login(c *gin.Context) {
	var in LoginInput
	if !bindJSON(c, &in) {
		return
	}
	session, err := h.svc.Login(c.Request.Context(), in)
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	setSessionCookies(c, session)
	c.JSON(http.StatusOK, toResponse(session.User))
}

func (h *Handler) refresh(c *gin.Context) {
	token, err := c.Cookie(RefreshCookie)
	if err != nil {
		apierr.Respond(c, errUnauthorized)
		return
	}
	session, err := h.svc.Refresh(c.Request.Context(), token)
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	setSessionCookies(c, session)
	c.JSON(http.StatusOK, toResponse(session.User))
}

func (h *Handler) logout(c *gin.Context) {
	if token, err := c.Cookie(RefreshCookie); err == nil {
		if err := h.svc.Logout(c.Request.Context(), token); err != nil {
			apierr.Respond(c, err)
			return
		}
	}
	clearSessionCookies(c)
	c.Status(http.StatusNoContent)
}

func (h *Handler) me(c *gin.Context) {
	user, err := h.svc.Profile(c.Request.Context(), CurrentUser(c).UserID)
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusOK, toResponse(user))
}

func bindJSON(c *gin.Context, dst any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	if err := c.ShouldBindJSON(dst); err != nil {
		apierr.Respond(c, apierr.Invalid("request body is not valid JSON"))
		return false
	}
	return true
}
