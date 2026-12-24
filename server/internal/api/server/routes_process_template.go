package server

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/openwende/cmdb/server/internal/api/handlers"
	"github.com/openwende/cmdb/server/internal/core/host_membership"
	"github.com/openwende/cmdb/server/internal/core/process"
	"github.com/openwende/cmdb/server/internal/core/resource_directory"
	"github.com/openwende/cmdb/server/internal/core/service_template"
)

// RegisterProcessRoutes 注册进程管理相关路由
func RegisterProcessRoutes(router *gin.Engine, db *gorm.DB) {
	registerProcessRoutes(router, handlers.NewProcessHandler(process.NewService(db)))
}

func registerProcessRoutes(router *gin.Engine, handler *handlers.ProcessHandler) {
	v1 := router.Group("/api/v1")
	{
		// 进程模板
		processTemplates := v1.Group("/process-templates")
		{
			processTemplates.POST("", handler.CreateProcessTemplate)
			processTemplates.GET("", handler.ListProcessTemplates)
			processTemplates.GET("/:id", handler.GetProcessTemplate)
			processTemplates.PUT("/:id", handler.UpdateProcessTemplate)
			processTemplates.DELETE("/:id", handler.DeleteProcessTemplate)
		}

		// 进程实例
		processes := v1.Group("/processes")
		{
			processes.POST("", handler.CreateProcess)
			processes.GET("", handler.ListProcesses)
			processes.POST("/batch", handler.BatchCreateProcesses)
			processes.GET("/:id", handler.GetProcess)
			processes.PUT("/:id", handler.UpdateProcess)
			processes.DELETE("/:id", handler.DeleteProcess)
			processes.POST("/:id/status", handler.UpdateProcessStatus)
		}

		// 主机进程
		v1.GET("/hosts/:id/processes", handler.ListHostProcessesWithStatus)

		// 模块进程摘要
		v1.GET("/modules/:id/process-summary", handler.GetModuleProcessSummary)
	}
}

// RegisterServiceTemplateRoutes 注册服务模板相关路由
func RegisterServiceTemplateRoutes(router *gin.Engine, db *gorm.DB) {
	registerServiceTemplateRoutes(router, handlers.NewServiceTemplateHandler(service_template.NewService(db)))
}

func registerServiceTemplateRoutes(router *gin.Engine, handler *handlers.ServiceTemplateHandler) {
	v1 := router.Group("/api/v1")
	{
		// 服务模板
		serviceTemplates := v1.Group("/service-templates")
		{
			serviceTemplates.POST("", handler.CreateServiceTemplate)
			serviceTemplates.GET("", handler.ListServiceTemplates)
			serviceTemplates.GET("/:id", handler.GetServiceTemplate)
			serviceTemplates.PUT("/:id", handler.UpdateServiceTemplate)
			serviceTemplates.DELETE("/:id", handler.DeleteServiceTemplate)
			serviceTemplates.POST("/:id/process-templates", handler.AddProcessTemplate)
			serviceTemplates.DELETE("/:id/process-templates/:ptid", handler.RemoveProcessTemplate)
			serviceTemplates.POST("/:id/create-module", handler.CreateModuleFromTemplate)
			serviceTemplates.POST("/:id/sync", handler.SyncModules)
		}

		// 集群模板
		setTemplates := v1.Group("/set-templates")
		{
			setTemplates.POST("", handler.CreateSetTemplate)
			setTemplates.GET("", handler.ListSetTemplates)
			setTemplates.GET("/:id", handler.GetSetTemplate)
			setTemplates.DELETE("/:id", handler.DeleteSetTemplate)
			setTemplates.POST("/:id/create-set", handler.CreateSetFromTemplate)
		}
	}
}

// RegisterResourcePoolRoutes 注册资源池相关路由
func RegisterResourcePoolRoutes(router *gin.Engine, db *gorm.DB) {
	hms := host_membership.NewService(db, host_membership.NewResourceHistoryAuditRecorder())
	dirService := resource_directory.NewService(db, resource_directory.WithHostMembership(hms))
	registerResourcePoolRoutes(router, handlers.NewResourceDirectoryHandler(dirService))
}

func registerResourcePoolRoutes(router *gin.Engine, handler *handlers.ResourceDirectoryHandler) {
	v1 := router.Group("/api/v1/resource-pool")
	{
		// 资源目录
		directories := v1.Group("/directories")
		{
			directories.POST("", handler.CreateDirectory)
			directories.GET("", handler.ListDirectories)
			directories.GET("/tree", handler.GetDirectoryTree)
			directories.GET("/:id", handler.GetDirectory)
			directories.PUT("/:id", handler.UpdateDirectory)
			directories.DELETE("/:id", handler.DeleteDirectory)
			directories.POST("/:id/move", handler.MoveDirectory)
		}

		// 资源池主机
		hosts := v1.Group("/hosts")
		{
			hosts.GET("", handler.ListPoolHosts)
			hosts.GET("/:id/lifecycle", handler.GetHostLifecycle)
			hosts.POST("/import", handler.ImportHostsToPool)
			hosts.POST("/move", handler.MoveHostsInPool)
			hosts.POST("/allocate", handler.AllocateHosts)
			hosts.POST("/reclaim", handler.ReclaimHosts)
		}

		// 统计
		v1.GET("/statistics", handler.GetStatistics)
	}
}
