package handler

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"project/internal/config"
)

func New(deps Dependencies, cfg config.AdminConfig, logger *slog.Logger) *Handler {
	return &Handler{deps: deps, config: cfg, logger: logger}
}

func (h *Handler) InitRouters() *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	router.GET("/health", h.health)
	router.NoRoute(h.notFound)

	api := router.Group("/api/v1")
	api.GET("/categories", h.listMenuCategories)
	api.GET("/categories/:id", h.getMenuCategory)
	api.GET("/dishes", h.listVisibleDishes)
	api.GET("/dishes/:id", h.getVisibleDish)
	api.GET("/info", h.info)
	api.GET("/home", h.home)
	api.GET("/photos/:kind/:id", h.publicPhoto)
	api.POST("/admin/login", h.login)

	admin := api.Group("/admin", h.requireAdmin)
	admin.GET("/me", h.me)
	admin.POST("/logout", h.logout)
	admin.GET("/reports/views", h.dishViewsReport)
	admin.GET("/reports/popularity", h.dishPopularityReport)
	admin.GET("/reports/menu-composition", h.menuCompositionReport)
	admin.GET("/reports/allergens", h.allergenPrevalenceReport)
	admin.GET("/reports/ingredients", h.ingredientUsageReport)
	admin.GET("/reports/audit", h.changeHistoryReport)

	admin.GET("/categories", h.listCategories)
	admin.GET("/categories/:id", h.getCategory)
	admin.POST("/categories", h.createCategory)
	admin.PATCH("/categories/:id", h.updateCategory)
	admin.DELETE("/categories/:id", h.deleteCategory)

	admin.GET("/allergens", h.listAllergens)
	admin.GET("/allergens/:id", h.getAllergen)
	admin.POST("/allergens", h.createAllergen)
	admin.PATCH("/allergens/:id", h.updateAllergen)
	admin.DELETE("/allergens/:id", h.deleteAllergen)

	admin.GET("/ingredients", h.listIngredients)
	admin.GET("/ingredients/:id", h.getIngredient)
	admin.POST("/ingredients", h.createIngredient)
	admin.PATCH("/ingredients/:id", h.updateIngredient)
	admin.DELETE("/ingredients/:id", h.deleteIngredient)

	admin.GET("/dishes", h.listDishes)
	admin.GET("/dishes/:id", h.getDish)
	admin.POST("/dishes", h.createDish)
	admin.PATCH("/dishes/:id", h.updateDish)
	admin.PUT("/dishes/:id/stop", h.stopDish)
	admin.PUT("/dishes/:id/archive", h.archiveDish)
	admin.DELETE("/dishes/:id", h.deleteDish)

	admin.GET("/promotions", h.listPromotions)
	admin.GET("/promotions/:id", h.getPromotion)
	admin.POST("/promotions", h.createPromotion)
	admin.PUT("/promotions/:id", h.updatePromotion)
	admin.DELETE("/promotions/:id", h.deletePromotion)

	admin.POST("/dishes/:id/photos", h.uploadDishPhoto)
	admin.GET("/info", h.info)
	admin.PATCH("/info", h.saveRestaurant)
	admin.POST("/info/:id/photos", h.uploadRestaurantPhoto)
	admin.GET("/photos/:kind/:id", h.getPhoto)
	admin.DELETE("/photos/:kind/:id", h.deletePhoto)
	return router
}
