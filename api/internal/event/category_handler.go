package event

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/AgnesFau/queuetix/api/internal/platform/apierr"
	"github.com/AgnesFau/queuetix/api/internal/platform/request"
)

func (h *Handler) createCategory(c *gin.Context) {
	eventID, ok := pathID(c, "id", errEventNotFound)
	if !ok {
		return
	}
	var in CategoryInput
	if !request.BindJSON(c, &in) {
		return
	}
	created, err := h.svc.CreateCategory(c.Request.Context(), eventID, in)
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusCreated, toAdminCategory(created))
}

func (h *Handler) updateCategory(c *gin.Context) {
	id, ok := pathID(c, "id", errCategoryNotFound)
	if !ok {
		return
	}
	var in UpdateCategoryInput
	if !request.BindJSON(c, &in) {
		return
	}
	updated, err := h.svc.UpdateCategory(c.Request.Context(), id, in)
	if err != nil {
		apierr.Respond(c, err)
		return
	}
	c.JSON(http.StatusOK, toAdminCategory(updated))
}

func (h *Handler) deleteCategory(c *gin.Context) {
	id, ok := pathID(c, "id", errCategoryNotFound)
	if !ok {
		return
	}
	if err := h.svc.DeleteCategory(c.Request.Context(), id); err != nil {
		apierr.Respond(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
