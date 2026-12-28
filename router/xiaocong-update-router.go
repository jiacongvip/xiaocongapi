package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

// SetXiaocongUpdateRouter registers the Xiaocongseek desktop update feed,
// installer downloads and root-only release management endpoints.
func SetXiaocongUpdateRouter(router *gin.Engine) {
	public := router.Group("/xiaocongseek")
	{
		public.GET("/latest.json", controller.GetXiaocongUpdateManifest)
		public.GET("/files/:name", controller.DownloadXiaocongUpdateFile)
	}

	admin := router.Group("/api/xiaocong/updates")
	admin.Use(middleware.RootAuth())
	{
		admin.GET("", controller.ListXiaocongUpdates)
		admin.POST("/upload", controller.UploadXiaocongUpdate)
		admin.POST("/publish", controller.PublishXiaocongUpdate)
		admin.POST("/rollback", controller.RollbackXiaocongUpdate)
	}

	// 站点 Logo：后台系统设置上传，公网通过 /xiaocongseek/branding/logo/:name 读取
	public.GET("/branding/logo/:name", controller.GetXiaocongBrandingLogo)
	branding := router.Group("/api/xiaocong/branding")
	branding.Use(middleware.RootAuth())
	{
		branding.POST("/logo", controller.UploadXiaocongBrandingLogo)
		branding.DELETE("/logo", controller.ResetXiaocongBrandingLogo)
	}
}
