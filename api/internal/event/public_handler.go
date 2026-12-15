package event

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

func (h *Handler) PublicRoutes(r gin.IRouter) {
	r.GET("/events", h.publicList)
	r.GET("/events/:slug", h.publicDetail)
}

type publicEventResponse struct {
	ID           string    `json:"id"`
	Slug         string    `json:"slug"`
	Name         string    `json:"name"`
	Venue        string    `json:"venue"`
	StartsAt     time.Time `json:"starts_at"`
	SaleOpensAt  time.Time `json:"sale_opens_at"`
	SaleClosesAt time.Time `json:"sale_closes_at"`
}

func toPublicResponse(e Event) publicEventResponse {
	return publicEventResponse{
		ID: e.ID, Slug: e.Slug, Name: e.Name, Venue: e.Venue,
		StartsAt: e.StartsAt.UTC(), SaleOpensAt: e.SaleOpensAt.UTC(), SaleClosesAt: e.SaleClosesAt.UTC(),
	}
}

func (h *Handler) publicList(c *gin.Context) {
	events, err := h.svc.Published(c.Request.Context())
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	out := make([]publicEventResponse, len(events))
	for i, e := range events {
		out[i] = toPublicResponse(e)
	}
	c.JSON(http.StatusOK, gin.H{"events": out})
}

type publicCategoryResponse struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Price int64  `json:"price"`
}

type publicDetailResponse struct {
	publicEventResponse
	Categories []publicCategoryResponse `json:"categories"`
}

func (h *Handler) publicDetail(c *gin.Context) {
	e, err := h.svc.PublishedBySlug(c.Request.Context(), c.Param("slug"))
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	out := publicDetailResponse{publicEventResponse: toPublicResponse(e), Categories: make([]publicCategoryResponse, len(e.Categories))}
	for i, cat := range e.Categories {
		out.Categories[i] = publicCategoryResponse{ID: cat.ID, Name: cat.Name, Price: cat.Price}
	}
	c.JSON(http.StatusOK, out)
}
