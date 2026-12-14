package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

// SetXiaocongUploadRouter registers media publishing for the digital human
// workbench and the administrator endpoints for its Qiniu bucket.
func SetXiaocongUploadRouter(router *gin.Engine) {
	group := router.Group("/v1/xiaocong")
	group.Use(middleware.RouteTag("relay"), middleware.TokenAuth())
	{
		group.GET("/uploads/status", controller.GetXiaocongUploadStatus)
		group.POST("/uploads", controller.UploadXiaocongMedia)
	}

	// 公共造型素材库：工作台只读，管理员在小葱 API 后台维护
	styleRelay := router.Group("/v1/xiaocong/style-library")
	styleRelay.Use(middleware.RouteTag("relay"), middleware.TokenAuth())
	{
		styleRelay.GET("", controller.GetXiaocongStyleLibrary)
	}

	styleAdmin := router.Group("/api/xiaocong/style-library")
	styleAdmin.Use(middleware.RootAuth())
	{
		styleAdmin.GET("", controller.GetXiaocongStyleLibrary)
		styleAdmin.PUT("", controller.UpdateXiaocongStyleLibrary)
		styleAdmin.POST("/upload", controller.UploadXiaocongStyleImage)
	}

	admin := router.Group("/api/xiaocong/qiniu")
	admin.Use(middleware.RootAuth())
	{
		admin.GET("", controller.GetQiniuSettings)
		admin.PUT("", controller.UpdateQiniuSettings)
	}

	// 客户端工作台总控配置：桌面客户端只读热更新，管理员在后台可视化维护
	studioClient := router.Group("/api/client")
	studioClient.Use(middleware.RouteTag("relay"), middleware.TokenAuth())
	{
		studioClient.GET("/studio-config", controller.GetXiaocongStudioConfig)
	}

	studioAdmin := router.Group("/api/xiaocong/studio-config")
	studioAdmin.Use(middleware.RootAuth())
	{
		studioAdmin.GET("", controller.GetXiaocongStudioConfig)
		studioAdmin.PUT("", controller.UpdateXiaocongStudioConfig)
		studioAdmin.POST("/upload", controller.UploadXiaocongStudioAsset)
	}
}
