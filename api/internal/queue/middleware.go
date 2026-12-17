package queue

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/auth"
	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
)

const AdmissionHeader = "X-Admission-Token"

var errAdmissionRequired = apierr.New(http.StatusForbidden, "admission_required", "wait for your turn in the queue first")

func (a *Admissions) Require() gin.HandlerFunc {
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
		valid, err := a.Valid(c.Request.Context(), strings.ToLower(in.EventID), auth.CurrentUser(c).UserID, c.GetHeader(AdmissionHeader))
		if err != nil {
			apierr.Respond(c, err)
			return
		}
		if !valid {
			apierr.Respond(c, errAdmissionRequired)
			return
		}
		c.Next()
	}
}
