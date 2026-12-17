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

func (h *Handler) Routes(r gin.IRouter, requireUser gin.HandlerFunc) {
	r.POST("/queue/:event/join", requireUser, h.join)
}

func (h *Handler) join(c *gin.Context) {
	if err := h.svc.Join(c.Request.Context(), c.Param("event"), auth.CurrentUser(c).UserID, time.Now()); err != nil {
		apierr.Respond(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
