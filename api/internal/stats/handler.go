package stats

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) AdminRoutes(r gin.IRouter) {
	r.GET("/events/:id/stats", h.eventStats)
}

type categoryResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Price     int64  `json:"price"`
	Quota     int    `json:"quota"`
	Sold      int    `json:"sold"`
	Pending   int    `json:"pending"`
	Available *int   `json:"available"`
	Revenue   int64  `json:"revenue"`
}

type totalsResponse struct {
	Quota     int   `json:"quota"`
	Sold      int   `json:"sold"`
	Pending   int   `json:"pending"`
	Available int   `json:"available"`
	Revenue   int64 `json:"revenue"`
}

type queueResponse struct {
	Waiting     int64  `json:"waiting"`
	State       string `json:"state"`
	HoldsActive int    `json:"holds_active"`
}

type statsResponse struct {
	EventID    string             `json:"event_id"`
	Categories []categoryResponse `json:"categories"`
	Totals     totalsResponse     `json:"totals"`
	Orders     map[string]int     `json:"orders"`
	Queue      queueResponse      `json:"queue"`
	UpdatedAt  time.Time          `json:"updated_at"`
}

func (h *Handler) eventStats(c *gin.Context) {
	s, err := h.svc.EventStats(c.Request.Context(), c.Param("id"))
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	resp := statsResponse{
		EventID: s.EventID, Categories: []categoryResponse{}, Orders: s.Orders,
		Queue:     queueResponse{Waiting: s.QueueLength, State: s.QueueState, HoldsActive: s.HoldsActive},
		UpdatedAt: s.At.UTC(),
	}
	for _, cat := range s.Categories {
		revenue := int64(cat.Sold) * cat.Price
		resp.Categories = append(resp.Categories, categoryResponse{
			ID: cat.ID, Name: cat.Name, Price: cat.Price, Quota: cat.Quota, Sold: cat.Sold,
			Pending: cat.Pending, Available: cat.Available, Revenue: revenue,
		})
		resp.Totals.Quota += cat.Quota
		resp.Totals.Sold += cat.Sold
		resp.Totals.Pending += cat.Pending
		resp.Totals.Revenue += revenue
		if cat.Available != nil {
			resp.Totals.Available += *cat.Available
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, resp)
}
