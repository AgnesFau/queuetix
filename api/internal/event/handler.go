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
	r.GET("/events", h.list)
	r.POST("/events", h.create)
	r.PATCH("/events/:id", h.update)
	r.POST("/events/:id/publish", h.publish)
	r.POST("/events/:id/categories", h.createCategory)
	r.PATCH("/categories/:id", h.updateCategory)
	r.DELETE("/categories/:id", h.deleteCategory)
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

type adminCategoryResponse struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Price int64  `json:"price"`
	Quota int    `json:"quota"`
	Sold  int    `json:"sold"`
}

type adminEventWithCategories struct {
	adminEventResponse
	Categories []adminCategoryResponse `json:"categories"`
}

func toAdminCategory(c Category) adminCategoryResponse {
	return adminCategoryResponse{ID: c.ID, Name: c.Name, Price: c.Price, Quota: c.Quota, Sold: c.Sold}
}

func (h *Handler) list(c *gin.Context) {
	events, err := h.svc.List(c.Request.Context())
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	out := make([]adminEventWithCategories, len(events))
	for i, e := range events {
		out[i] = adminEventWithCategories{adminEventResponse: toAdminResponse(e), Categories: make([]adminCategoryResponse, len(e.Categories))}
		for j, cat := range e.Categories {
			out[i].Categories[j] = toAdminCategory(cat)
		}
	}
	c.JSON(http.StatusOK, gin.H{"events": out})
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

func (h *Handler) publish(c *gin.Context) {
	id, ok := pathID(c, "id", errEventNotFound)
	if !ok {
		return
	}
	e, err := h.svc.Publish(c.Request.Context(), id)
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
