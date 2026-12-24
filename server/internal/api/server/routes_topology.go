package server

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/openwende/cmdb/server/internal/api/handlers"
	"github.com/openwende/cmdb/server/internal/core/host_membership"
	"github.com/openwende/cmdb/server/internal/core/mainline"
	"github.com/openwende/cmdb/server/internal/core/topology"
)

// RegisterTopologyRoutes 注册业务拓扑路由
func RegisterTopologyRoutes(router *gin.Engine, db *gorm.DB) {
	RegisterTopologyRoutesWithBusinessHandler(router, db, nil)
}

// RegisterTopologyRoutesWithBusinessHandler 注册业务拓扑路由，并将空闲机池初始化器注入 businessHandler
func RegisterTopologyRoutesWithBusinessHandler(router *gin.Engine, db *gorm.DB, businessHandler *handlers.BusinessHandler) {
	mainlineService := mainline.NewService(db)
	hms := host_membership.NewService(db, host_membership.NewResourceHistoryAuditRecorder())
	service := topology.NewService(db, mainlineService, topology.WithHostMembership(hms))
	aggregateService := topology.NewAggregateService(db, service, mainlineService)
	handler := handlers.NewTopologyHandler(service, aggregateService)

	if businessHandler != nil {
		businessHandler.SetTopologyInitializer(service.InitializeBusinessTopology)
	}

	registerTopologyRoutes(router, handler)
}

func registerTopologyRoutes(router *gin.Engine, handler *handlers.TopologyHandler) {
	v1 := router.Group("/api/v1/topology")
	{
		// ========== 拓扑树 ==========
		v1.GET("/tree", handler.GetTopologyTree)
		v1.GET("/nodes/:id", handler.GetNodeDetail)
		v1.GET("/nodes/:id/hosts", handler.GetNodeHosts)
		v1.GET("/node-children/:type/:id", handler.GetNodeChildren)
		v1.GET("/statistics", handler.GetStatistics)

		// ========== 集群（Set）==========
		setsAPI := v1.Group("/sets")
		{
			setsAPI.POST("", handler.CreateSet)
			setsAPI.GET("", handler.ListSets)
			setsAPI.GET("/:id", handler.GetSet)
			setsAPI.PUT("/:id", handler.UpdateSet)
			setsAPI.DELETE("/:id", handler.DeleteSet)
			setsAPI.POST("/:id/move", handler.MoveSet)
		}

		// ========== 模块（Module）==========
		modulesAPI := v1.Group("/modules")
		{
			modulesAPI.POST("", handler.CreateModule)
			modulesAPI.GET("", handler.ListModules)
			modulesAPI.GET("/:id", handler.GetModule)
			modulesAPI.PUT("/:id", handler.UpdateModule)
			modulesAPI.DELETE("/:id", handler.DeleteModule)
			modulesAPI.POST("/:id/move", handler.MoveModule)
			modulesAPI.GET("/:id/hosts", handler.GetModuleHosts)
		}

		// ========== 主机转移 ==========
		hostsAPI := v1.Group("/hosts")
		{
			hostsAPI.POST("/transfer", handler.TransferHosts)
			hostsAPI.POST("/transfer-to-pool", handler.TransferHostsToPool)
		}

		// ========== 业务拓扑初始化 ==========
		businessesAPI := v1.Group("/businesses")
		{
			businessesAPI.POST("/:id/initialize", handler.InitializeBusinessTopology)
		}
	}
}
