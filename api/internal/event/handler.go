package event

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) AdminRoutes(r gin.IRouter) {
	r.POST("/events", h.create)
}

type adminEventResponse struct {
	ID            string    `json:"id"`
	Slug          string    `json:"slug"`
	Name          string    `json:"name"`
	Venue         string    `json:"venue"`
	StartsAt      time.Time `json:"starts_at"`
	SaleOpensAt   time.Time `json:"sale_opens_at"`
	SaleClosesAt  time.Time `json:"sale_closes_at"`
	AdmissionRate int       `json:"admission_rate"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

func toAdminResponse(e Event) adminEventResponse {
	return adminEventResponse{
		ID: e.ID, Slug: e.Slug, Name: e.Name, Venue: e.Venue,
		StartsAt: e.StartsAt.UTC(), SaleOpensAt: e.SaleOpensAt.UTC(), SaleClosesAt: e.SaleClosesAt.UTC(),
		AdmissionRate: e.AdmissionRate, Status: e.Status, CreatedAt: e.CreatedAt.UTC(),
	}
}

func (h *Handler) create(c *gin.Context) {
	var in CreateInput
	if !request.BindJSON(c, &in) {
		return
	}
	e, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusCreated, toAdminResponse(e))
}
