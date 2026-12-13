package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"project/docs"
)

func (h *Handler) redirectSwagger(c *gin.Context) {
	c.Redirect(http.StatusTemporaryRedirect, "/swagger/index.html")
}

func (h *Handler) swaggerUI(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", docs.SwaggerHTML())
}

func (h *Handler) swaggerDocument(c *gin.Context) {
	data, err := docs.OpenAPIJSON()
	if err != nil {
		h.respond(c, nil, err)
		return
	}
	c.Data(http.StatusOK, "application/json", data)
}
