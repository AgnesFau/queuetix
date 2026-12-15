package event

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
)

func (h *Handler) RequireOpenSale() gin.HandlerFunc {
	return func(c *gin.Context) {
		body, ok := request.Body(c)
		if !ok {
			return
		}
		var in struct {
			EventID string `json:"event_id"`
		}
		if err := json.Unmarshal(body, &in); err != nil {
			apierr.Respond(c, apierr.Invalid("request body is not valid JSON"))
			return
		}
		if err := h.svc.CheckSaleOpen(c.Request.Context(), in.EventID, time.Now()); err != nil {
			apierr.Respond(c, err)
			return
		}
		c.Next()
	}
}
