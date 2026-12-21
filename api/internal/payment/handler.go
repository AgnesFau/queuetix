package payment

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Routes(r gin.IRouter, requireUser gin.HandlerFunc, limit ...gin.HandlerFunc) {
	r.POST("/orders/:id/pay", append(append([]gin.HandlerFunc{requireUser}, limit...), h.pay)...)
	r.POST("/payments/webhook", h.webhook)
}

func (h *Handler) pay(c *gin.Context) {
	checkout, err := h.svc.Pay(c.Request.Context(), auth.CurrentUser(c).UserID, c.Param("id"))
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusOK, checkout)
}

func (h *Handler) webhook(c *gin.Context) {
	body, ok := request.Body(c)
	if !ok {
		return
	}
	if err := h.svc.HandleNotification(c.Request.Context(), body); err != nil {
		var public *apierr.Error
		if !errors.As(err, &public) {
			err = fmt.Errorf("%w: %w", errTryAgain, err)
		}
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
