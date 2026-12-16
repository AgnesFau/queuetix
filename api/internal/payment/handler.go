package payment

import (
	"net/http"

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
	r.POST("/orders/:id/pay", requireUser, h.pay)
}

func (h *Handler) pay(c *gin.Context) {
	checkout, err := h.svc.Pay(c.Request.Context(), auth.CurrentUser(c).UserID, c.Param("id"))
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusOK, checkout)
}
