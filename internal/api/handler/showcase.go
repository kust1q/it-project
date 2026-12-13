package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) info(c *gin.Context) {
	restaurant, err := h.deps.Showcase.Restaurant(c.Request.Context())
	h.respond(c, toRestaurantResponse(restaurant), err)
}

func (h *Handler) saveRestaurant(c *gin.Context) {
	var input restaurantRequest
	if !bindJSON(c, &input) {
		return
	}
	id, created, err := h.deps.Showcase.SaveRestaurant(c.Request.Context(), input.toEntity())
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	h.respondStatus(c, status, gin.H{"id": id}, err)
}

func (h *Handler) home(c *gin.Context) {
	home, err := h.deps.Showcase.Home(c.Request.Context())
	h.respond(c, toHomeResponse(home), err)
}
