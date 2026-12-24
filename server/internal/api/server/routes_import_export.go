package server

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/openwende/cmdb/server/internal/api/handlers"
	"github.com/openwende/cmdb/server/internal/core/dynamic_model"
)

// RegisterImportExportRoutes 注册导入导出路由
func RegisterImportExportRoutes(router *gin.Engine, db *gorm.DB, uploadDir string) {
	service := dynamic_model.NewService(db)
	registerImportExportRoutes(router, handlers.NewImportExportHandler(service, uploadDir))
}

func registerImportExportRoutes(router *gin.Engine, handler *handlers.ImportExportHandler) {
	v1 := router.Group("/api/v1")
	{
		v1.GET("/dynamic-models/:uid/template", handler.DownloadTemplate)
		v1.GET("/dynamic-models/:uid/template-info", handler.GetTemplateInfo)
		v1.POST("/dynamic-models/:uid/import", handler.UploadAndImport)
		v1.POST("/dynamic-models/:uid/validate-template", handler.ValidateTemplate)
		v1.GET("/dynamic-models/:uid/export", handler.ExportData)
		v1.GET("/dynamic-models/:uid/import-guide", handler.DownloadImportGuide)
	}
}
