package ticket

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
	r.GET("/me/tickets", requireUser, h.list)
	r.GET("/tickets/:id/qr", requireUser, h.qr)
}

type ticketResponse struct {
	ID           string        `json:"id"`
	OrderID      string        `json:"order_id"`
	Code         string        `json:"code"`
	Status       string        `json:"status"`
	CategoryName string        `json:"category_name"`
	Event        eventResponse `json:"event"`
}

type eventResponse struct {
	ID       string    `json:"id"`
	Slug     string    `json:"slug"`
	Name     string    `json:"name"`
	Venue    string    `json:"venue"`
	StartsAt time.Time `json:"starts_at"`
}

func (h *Handler) list(c *gin.Context) {
	tickets, err := h.svc.List(c.Request.Context(), auth.CurrentUser(c).UserID)
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	out := make([]ticketResponse, len(tickets))
	for i, t := range tickets {
		out[i] = ticketResponse{
			ID: t.ID, OrderID: t.OrderID, Code: t.Code, Status: t.Status, CategoryName: t.CategoryName,
			Event: eventResponse{ID: t.EventID, Slug: t.EventSlug, Name: t.EventName, Venue: t.EventVenue, StartsAt: t.StartsAt.UTC()},
		}
	}
	c.JSON(http.StatusOK, gin.H{"tickets": out})
}

func (h *Handler) qr(c *gin.Context) {
	png, err := h.svc.QRCode(c.Request.Context(), auth.CurrentUser(c).UserID, c.Param("id"))
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, "image/png", png)
}
