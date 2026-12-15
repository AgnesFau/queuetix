package event

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
	"github.com/AgnesFau/queuetix/api/internal/platform/uuid"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) AdminRoutes(r gin.IRouter) {
	r.POST("/events", h.create)
	r.PATCH("/events/:id", h.update)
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

func (h *Handler) update(c *gin.Context) {
	id, ok := pathID(c, "id", errEventNotFound)
	if !ok {
		return
	}
	var in UpdateInput
	if !request.BindJSON(c, &in) {
		return
	}
	e, err := h.svc.Update(c.Request.Context(), id, in)
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusOK, toAdminResponse(e))
}

func pathID(c *gin.Context, name string, notFound *apierr.Error) (string, bool) {
	id := c.Param(name)
	if !uuid.Valid(id) {
		apierr.Respond(c, notFound)
		return "", false
	}
	return id, true
}
