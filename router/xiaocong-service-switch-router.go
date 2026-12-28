package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

// SetXiaocongServiceSwitchRouter 注册上游服务开关管理接口（仅管理员）。
func SetXiaocongServiceSwitchRouter(router *gin.Engine) {
	admin := router.Group("/api/xiaocong/service-switches")
	admin.Use(middleware.AdminAuth())
	{
		admin.GET("", controller.GetXiaocongServiceSwitches)
		admin.POST("/toggle", controller.PostXiaocongServiceSwitchToggle)
	}
}
