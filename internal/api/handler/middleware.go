package handler

import (
	"github.com/gin-gonic/gin"

	"project/internal/domain/entity"
)

const (
	sessionCookie     = "admin_session"
	adminContextKey   = "admin"
	sessionContextKey = "admin_session"
)

func (h *Handler) requireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(sessionCookie)
		if err != nil {
			unauthorized(c)
			c.Abort()
			return
		}
		admin, err := h.admin.Authenticate(c.Request.Context(), token)
		if err != nil {
			h.respond(c, nil, err)
			c.Abort()
			return
		}
		c.Set(adminContextKey, admin)
		c.Request = c.Request.WithContext(entity.WithAdminID(c.Request.Context(), admin.ID))
		c.Set(sessionContextKey, token)
		c.Next()
	}
}
