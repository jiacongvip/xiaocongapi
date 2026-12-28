package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

// SetXiaocongGatewayRouter registers the intelligent API gateway: downstream
// callers submit tasks with api_code + xianlu through /v1/xiaocong/gateway,
// while the admin console manages groups, lines and workflows under
// /api/xiaocong/gateway.
func SetXiaocongGatewayRouter(router *gin.Engine) {
	group := router.Group("/v1/xiaocong/gateway")
	group.Use(middleware.RouteTag("relay"), middleware.TokenAuth())
	{
		group.POST("/task", controller.SubmitXiaocongGatewayTask)
		group.GET("/task/:id", controller.GetXiaocongGatewayTask)
	}

	admin := router.Group("/api/xiaocong/gateway")
	admin.Use(middleware.RootAuth())
	{
		admin.GET("/config", controller.GetXiaocongGatewayConfig)
		admin.PUT("/config", controller.UpdateXiaocongGatewayConfig)
		admin.POST("/test-run", controller.TestRunXiaocongGateway)
		admin.GET("/tasks", controller.ListXiaocongGatewayTasks)
		admin.GET("/tasks/:id", controller.GetXiaocongGatewayTaskDetail)
		admin.POST("/tasks/:id/retry", controller.RetryXiaocongGatewayTask)
		admin.POST("/tasks/:id/resolve-pending-review", controller.ResolveXiaocongGatewayPendingReview)
		admin.GET("/billing/reconciliation", controller.GetXiaocongBillingReconciliation)
		admin.POST("/billing/recovery/run", controller.RunXiaocongBillingRecovery)
	}
}
