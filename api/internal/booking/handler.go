package booking

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/idempotency"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Routes(r gin.IRouter, requireUser gin.HandlerFunc, checkout ...gin.HandlerFunc) {
	r.POST("/orders", append(append([]gin.HandlerFunc{requireUser}, checkout...), h.create)...)
}

type orderResponse struct {
	ID          string         `json:"id"`
	EventID     string         `json:"event_id"`
	Status      string         `json:"status"`
	TotalAmount int64          `json:"total_amount"`
	ExpiresAt   time.Time      `json:"expires_at"`
	CreatedAt   time.Time      `json:"created_at"`
	Items       []itemResponse `json:"items"`
}

type itemResponse struct {
	CategoryID string `json:"category_id"`
	Quantity   int    `json:"quantity"`
	UnitPrice  int64  `json:"unit_price"`
}

func toResponse(o Order) orderResponse {
	out := orderResponse{
		ID: o.ID, EventID: o.EventID, Status: o.Status, TotalAmount: o.TotalAmount,
		ExpiresAt: o.ExpiresAt.UTC(), CreatedAt: o.CreatedAt.UTC(), Items: make([]itemResponse, len(o.Items)),
	}
	for i, item := range o.Items {
		out.Items[i] = itemResponse(item)
	}
	return out
}

func (h *Handler) create(c *gin.Context) {
	var in CreateInput
	if !request.BindJSON(c, &in) {
		return
	}
	order, err := h.svc.Create(c.Request.Context(), auth.CurrentUser(c).UserID, idempotency.Key(c), in)
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusCreated, toResponse(order))
}
