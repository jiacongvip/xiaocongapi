package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

// SetXiaocongHotspotRouter registers unified hotspot & viral video search APIs
// backed by TikHub (with server-side TTL caching). Callers authenticate with a
// normal sk- token so the upstream TikHub API token stays strictly on server.
func SetXiaocongHotspotRouter(router *gin.Engine) {
	group := router.Group("/v1/xiaocong/hotspot")
	group.Use(middleware.RouteTag("relay"), middleware.TokenAuth())
	{
		group.GET("/douyin/hot-search", controller.GetXiaocongDouyinHotSearch)
		group.POST("/douyin/video-search", controller.PostXiaocongDouyinVideoSearch)
	}
}
