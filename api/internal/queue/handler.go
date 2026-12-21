package queue

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Routes(r gin.IRouter, requireUser gin.HandlerFunc, limit ...gin.HandlerFunc) {
	before := append([]gin.HandlerFunc{requireUser}, limit...)
	r.POST("/queue/:event/join", append(before, h.join)...)
	r.GET("/queue/:event/status", append(before, h.status)...)
}

func (h *Handler) join(c *gin.Context) {
	if err := h.svc.Join(c.Request.Context(), c.Param("event"), auth.CurrentUser(c).UserID, time.Now()); err != nil {
		apierr.Respond(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type statusResponse struct {
	State         string `json:"state"`
	Position      *int   `json:"position"`
	EstimatedWait *int   `json:"estimated_wait"`
	RetryAfter    *int   `json:"retry_after"`
	Token         string `json:"admission_token,omitempty"`
}

func (h *Handler) status(c *gin.Context) {
	status, err := h.svc.Status(c.Request.Context(), c.Param("event"), auth.CurrentUser(c).UserID, time.Now())
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, statusResponse{
		State:         status.State,
		Position:      optional(status.Position),
		EstimatedWait: optional(int(status.EstimatedWait.Seconds())),
		RetryAfter:    optional(int(status.RetryAfter.Seconds())),
		Token:         status.Token,
	})
}

func optional(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}
