package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

// SetXiaocongAutoDLRouter 注册 AutoDL.Art 应用实例控制插件。
//
// 普通 sk- 令牌只能查询状态、触发幂等 ensure（需要时才开机）；
// 手动开机关机属于高影响操作，只允许后台管理员调用。
func SetXiaocongAutoDLRouter(router *gin.Engine) {
	group := router.Group("/v1/xiaocong/autodl")
	group.Use(middleware.RouteTag("relay"), middleware.TokenAuth())
	{
		group.GET("/status", controller.GetXiaocongAutoDLStatus)
		group.POST("/ensure", controller.PostXiaocongAutoDLEnsure)
	}

	admin := router.Group("/api/xiaocong/autodl")
	admin.Use(middleware.AdminAuth())
	{
		admin.GET("/status", controller.GetXiaocongAutoDLStatus)
		admin.POST("/ensure", controller.PostXiaocongAutoDLEnsure)
		admin.POST("/power-on", controller.PostXiaocongAutoDLPowerOn)
		admin.POST("/power-off", controller.PostXiaocongAutoDLPowerOff)
		admin.GET("/fallback", controller.GetXiaocongAutoDLFallbackConfig)
		admin.POST("/fallback", controller.PostXiaocongAutoDLFallbackConfig)
		admin.GET("/token", controller.GetXiaocongAutoDLTokenConfig)
		admin.POST("/token", controller.PostXiaocongAutoDLTokenConfig)
		admin.GET("/instances", controller.GetXiaocongAutoDLInstancesConfig)
		admin.POST("/instances", controller.PostXiaocongAutoDLInstancesConfig)
		admin.POST("/discover", controller.PostXiaocongAutoDLDiscover)
		admin.GET("/auto-poweroff", controller.GetXiaocongAutoDLPowerOffConfig)
		admin.POST("/auto-poweroff", controller.PostXiaocongAutoDLPowerOffConfig)
	}
}
