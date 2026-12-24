package server

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/openwende/cmdb/server/internal/api/handlers"
	"github.com/openwende/cmdb/server/internal/core/service_category"
)

func RegisterServiceCategoryRoutes(router *gin.Engine, db *gorm.DB) {
	registerServiceCategoryRoutes(router, handlers.NewServiceCategoryHandler(service_category.NewService(db)))
}

func registerServiceCategoryRoutes(router *gin.Engine, handler *handlers.ServiceCategoryHandler) {
	v1 := router.Group("/api/v1")
	{
		v1.GET("/service-categories", handler.ListCategories)
	}
}
