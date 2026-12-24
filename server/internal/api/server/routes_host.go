package server

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/openwende/cmdb/server/internal/api/handlers"
	"github.com/openwende/cmdb/server/internal/core/cloud_area"
	"github.com/openwende/cmdb/server/internal/core/host"
	"github.com/openwende/cmdb/server/internal/storage"
)

// RegisterHostRoutes 注册主机相关路由（包括云区域）
func RegisterHostRoutes(router *gin.Engine, db *gorm.DB) {
	hostRepo := storage.NewHostRepository(db)
	cloudAreaRepo := storage.NewCloudAreaRepository(db)

	hostService := host.NewService(hostRepo, cloudAreaRepo, host.WithAuditRecorder(host.NewResourceHistoryAuditRecorder(db)))
	cloudAreaService := cloud_area.NewService(cloudAreaRepo)

	registerHostRoutes(
		router,
		handlers.NewHostHandler(hostService),
		handlers.NewHostDetailHandler(storage.NewHostDetailRepository(db)),
		handlers.NewCloudAreaHandler(cloudAreaService),
	)
}

func registerHostRoutes(
	router *gin.Engine,
	hostHandler *handlers.HostHandler,
	hostDetailHandler *handlers.HostDetailHandler,
	cloudAreaHandler *handlers.CloudAreaHandler,
) {
	v1 := router.Group("/api/v1")
	{
		// 云区域路由
		cloudAreas := v1.Group("/cloud-areas")
		{
			cloudAreas.POST("", cloudAreaHandler.CreateCloudArea)
			cloudAreas.GET("", cloudAreaHandler.ListCloudAreas)
			cloudAreas.GET("/default", cloudAreaHandler.GetDefaultCloudArea)
			cloudAreas.GET("/:id", cloudAreaHandler.GetCloudArea)
			cloudAreas.PUT("/:id", cloudAreaHandler.UpdateCloudArea)
			cloudAreas.DELETE("/:id", cloudAreaHandler.DeleteCloudArea)
		}

		// 主机路由
		hosts := v1.Group("/hosts")
		{
			hosts.POST("", hostHandler.CreateHost)
			hosts.POST("/batch", hostHandler.BatchImportHosts)
			hosts.GET("", hostHandler.ListHosts)
			hosts.GET("/statistics", hostHandler.GetHostStatistics)
			hosts.GET("/display/:display_id", hostDetailHandler.GetHostByDisplayID)
			hosts.GET("/:id", hostHandler.GetHost)
			hosts.PUT("/:id", hostHandler.UpdateHost)
			hosts.PUT("/:id/custom-fields", hostHandler.UpdateHostCustomFields)
			hosts.DELETE("/:id", hostHandler.DeleteHost)
		}
	}
}
