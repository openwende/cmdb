package server

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/openwende/cmdb/server/internal/api/handlers"
	"github.com/openwende/cmdb/server/internal/core/dynamic_model"
	"github.com/openwende/cmdb/server/internal/core/instance"
)

func RegisterInstanceAggregateRoutes(router *gin.Engine, dynamicModelService dynamic_model.Service, db *gorm.DB) {
	aggregateService := instance.NewAggregateService(db, dynamicModelService)
	registerInstanceAggregateRoutes(
		router,
		handlers.NewInstanceAggregateHandler(aggregateService),
		handlers.NewDynamicModelHandler(dynamicModelService, db),
	)
}

func registerInstanceAggregateRoutes(
	router *gin.Engine,
	handler *handlers.InstanceAggregateHandler,
	dynamicHandler *handlers.DynamicModelHandler,
) {
	v1 := router.Group("/api/v1/instances")
	{
		v1.GET("", handler.ListInstances)
		v1.GET("/statistics", handler.GetInstanceStatistics)
		v1.GET("/:instanceKey/relation-capabilities", dynamicHandler.GetAggregateInstanceRelationCapabilities)
		v1.GET("/:instanceKey", handler.GetInstance)
	}
}
