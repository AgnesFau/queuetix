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
	r.GET("/orders/:id", requireUser, h.get)
	r.POST("/orders/:id/cancel", requireUser, h.cancel)
	r.GET("/me/orders", requireUser, h.list)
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

type detailResponse struct {
	ID          string               `json:"id"`
	Status      string               `json:"status"`
	TotalAmount int64                `json:"total_amount"`
	ExpiresAt   time.Time            `json:"expires_at"`
	CreatedAt   time.Time            `json:"created_at"`
	Event       eventResponse        `json:"event"`
	Items       []detailItemResponse `json:"items"`
}

type eventResponse struct {
	ID       string    `json:"id"`
	Slug     string    `json:"slug"`
	Name     string    `json:"name"`
	Venue    string    `json:"venue"`
	StartsAt time.Time `json:"starts_at"`
}

type detailItemResponse struct {
	itemResponse
	CategoryName string `json:"category_name"`
}

func toDetailResponse(d Detail) detailResponse {
	out := detailResponse{
		ID: d.ID, Status: d.Status, TotalAmount: d.TotalAmount,
		ExpiresAt: d.ExpiresAt.UTC(), CreatedAt: d.CreatedAt.UTC(),
		Event: eventResponse{ID: d.EventID, Slug: d.EventSlug, Name: d.EventName, Venue: d.EventVenue, StartsAt: d.StartsAt.UTC()},
		Items: make([]detailItemResponse, len(d.Items)),
	}
	for i, item := range d.Items {
		out.Items[i] = detailItemResponse{itemResponse: itemResponse(item.Item), CategoryName: item.CategoryName}
	}
	return out
}

func (h *Handler) get(c *gin.Context) {
	d, err := h.svc.Get(c.Request.Context(), auth.CurrentUser(c).UserID, c.Param("id"))
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusOK, toDetailResponse(d))
}

func (h *Handler) list(c *gin.Context) {
	orders, err := h.svc.List(c.Request.Context(), auth.CurrentUser(c).UserID)
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	out := make([]detailResponse, len(orders))
	for i, d := range orders {
		out[i] = toDetailResponse(d)
	}
	c.JSON(http.StatusOK, gin.H{"orders": out})
}

func (h *Handler) cancel(c *gin.Context) {
	d, err := h.svc.Cancel(c.Request.Context(), auth.CurrentUser(c).UserID, c.Param("id"))
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusOK, toDetailResponse(d))
}
