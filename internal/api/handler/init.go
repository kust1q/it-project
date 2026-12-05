package handler

import (
	"log/slog"
	"net/http"
	"time"

	"project/internal/services/media"

	"github.com/gin-gonic/gin"
)

func New(menu MenuService, showcase ShowcaseService, admin AdminService, logger *slog.Logger, sessionTTL time.Duration, cookieSecure bool) *Handler {
	return &Handler{menu: menu, showcase: showcase, admin: admin, logger: logger, sessionTTL: sessionTTL, cookieSecure: cookieSecure}
}

func (h *Handler) SetManagement(dishes DishManagementService, photos *media.Service) {
	h.dishService = dishes
	h.media = photos
}

func (h *Handler) SetCatalog(allergens AllergenAdminService, ingredients IngredientAdminService) {
	h.allergenService = allergens
	h.ingredientService = ingredients
}

func (h *Handler) InitRouters() *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	router.GET("/health", func(c *gin.Context) { c.Status(http.StatusOK) })
	api := router.Group("/api/v1")
	api.GET("/categories", h.categories)
	api.GET("/categories/:id", h.category)
	api.GET("/dishes", h.dishes)
	api.GET("/dishes/:id", h.dish)
	api.GET("/info", h.info)
	api.GET("/home", h.home)
	if h.media != nil {
		api.GET("/photos/:kind/:id", h.publicPhoto)
	}
	admin := api.Group("/admin")
	admin.POST("/login", h.login)
	protected := admin.Group("")
	protected.Use(h.requireAdmin())
	protected.GET("/me", h.me)
	protected.POST("/logout", h.logout)
	if categories, ok := h.admin.(CategoryAdminService); ok {
		h.RegisterCategoryAdmin(router, categories, h.requireAdmin())
	}
	if h.allergenService != nil {
		h.RegisterAllergenAdmin(router, h.allergenService, h.requireAdmin())
	}
	if h.ingredientService != nil {
		h.RegisterIngredientAdmin(router, h.ingredientService, h.requireAdmin())
	}
	if h.dishService != nil {
		protected.GET("/dishes", h.adminDishes)
		protected.GET("/dishes/:id", h.adminDish)
		protected.POST("/dishes", h.createDish)
		protected.PATCH("/dishes/:id", h.updateDish)
		protected.PUT("/dishes/:id/stop", h.stopDish)
		protected.PUT("/dishes/:id/archive", h.archiveDish)
	}
	if h.dishService != nil && h.media != nil {
		protected.DELETE("/dishes/:id", h.deleteDish)
		protected.POST("/dishes/:id/photos", h.uploadDishPhoto)
		protected.POST("/info/:id/photos", h.uploadRestaurantPhoto)
		protected.GET("/photos/:kind/:id", h.adminPhoto)
		protected.DELETE("/photos/:kind/:id", h.deletePhoto)
	}
	router.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "not_found", "message": "Endpoint not found"}})
	})
	return router
}
