package server

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/openwende/cmdb/server/internal/api/handlers"
	"github.com/openwende/cmdb/server/internal/core/dynamic_model"
	"github.com/openwende/cmdb/server/internal/core/instance"
)

// RegisterDynamicModelRoutes 注册动态模型路由及实例聚合路由。
func RegisterDynamicModelRoutes(router *gin.Engine, service dynamic_model.Service, db *gorm.DB) {
	handler := handlers.NewDynamicModelHandler(service, db)
	aggregateHandler := handlers.NewInstanceAggregateHandler(instance.NewAggregateService(db, service))
	registerDynamicModelRoutes(router, handler)
	registerInstanceAggregateRoutes(router, aggregateHandler, handler)
}

func registerDynamicModelRoutes(router *gin.Engine, handler *handlers.DynamicModelHandler) {
	v1 := router.Group("/api/v1")
	{
		// ========== 模型分组管理 ==========
		modelGroupsAPI := v1.Group("/model-groups")
		{
			modelGroupsAPI.GET("", handler.ListModelGroups)
			modelGroupsAPI.POST("", handler.CreateModelGroup)
		}

		// ========== 模型管理 ==========
		modelsAPI := v1.Group("/dynamic-models")
		{
			modelsAPI.POST("", handler.CreateModel)
			modelsAPI.GET("", handler.ListModels)
			modelsAPI.GET("/:uid", handler.GetModel)
			modelsAPI.PUT("/:uid", handler.UpdateModel)
			modelsAPI.DELETE("/:uid", handler.DeleteModel)

			// ========== 属性管理 ==========
			modelsAPI.POST("/:uid/attributes", handler.CreateAttribute)
			modelsAPI.GET("/:uid/attributes", handler.ListAttributes)
			modelsAPI.PUT("/:uid/attributes/:field_uid", handler.UpdateAttribute)
			modelsAPI.DELETE("/:uid/attributes/:field_uid", handler.DeleteAttribute)
			modelsAPI.GET("/:uid/schema", handler.GetSchema)
			modelsAPI.GET("/:uid/form-schema", handler.GetFormSchema)

			// ========== 模型关系管理 ==========
			modelsAPI.GET("/:uid/associations", handler.ListModelAssociations)
			modelsAPI.POST("/:uid/associations", handler.CreateModelAssociation)
			modelsAPI.PUT("/:uid/associations/:id", handler.UpdateModelAssociation)
			modelsAPI.DELETE("/:uid/associations/:id", handler.DeleteModelAssociation)
			modelsAPI.GET("/:uid/available-relations", handler.GetAvailableRelations)
			modelsAPI.GET("/:uid/relation-capabilities", handler.GetModelRelationCapabilities)

			// ========== 唯一规则管理 ==========
			modelsAPI.GET("/:uid/unique-rules", handler.ListUniqueRules)
			modelsAPI.POST("/:uid/unique-rules", handler.CreateUniqueRule)
			modelsAPI.PUT("/:uid/unique-rules/:id", handler.UpdateUniqueRule)
			modelsAPI.DELETE("/:uid/unique-rules/:id", handler.DeleteUniqueRule)
			modelsAPI.POST("/:uid/validate-unique", handler.ValidateUnique)

			// ========== 资源实例管理 ==========
			instancesAPI := modelsAPI.Group("/:uid/instances")
			{
				instancesAPI.POST("", handler.UpsertInstance)
				instancesAPI.GET("", handler.ListInstances)
				instancesAPI.GET("/:id", handler.GetInstance)
				instancesAPI.DELETE("/:id", handler.DeleteInstance)

				// 实例关联关系、影响分析与实际状态上报（P3）
				instancesAPI.GET("/:id/relation-capabilities", handler.GetInstanceRelationCapabilities)
				instancesAPI.GET("/:id/relations", handler.ListRelations)
				instancesAPI.GET("/:id/topology", handler.GetTopology)
				instancesAPI.GET("/:id/impact", handler.AnalyzeImpact)
				instancesAPI.POST("/:id/observed-state", handler.ReportObservedState)
				instancesAPI.GET("/:id/history", handler.GetResourceHistory)
			}
		}

		// ========== P3：自动发现、漂移对账与统一事件流 ==========
		v1.POST("/discovery/report", handler.ReportDiscovery)
		v1.GET("/drift", handler.ListDrift)
		v1.GET("/events", handler.ListEvents)

		// ========== 关联类型管理 ==========
		associationTypesAPI := v1.Group("/association-types")
		{
			associationTypesAPI.GET("", handler.ListAssociationTypes)
			associationTypesAPI.POST("", handler.CreateAssociationType)
			associationTypesAPI.PUT("/:uid", handler.UpdateAssociationType)
			associationTypesAPI.DELETE("/:uid", handler.DeleteAssociationType)
		}

		// ========== 关联关系管理（独立路由）==========
		relationsAPI := v1.Group("/dynamic-models/relations")
		{
			relationsAPI.POST("", handler.CreateRelation)
			relationsAPI.DELETE("/:id", handler.DeleteRelation)
		}
	}
}
