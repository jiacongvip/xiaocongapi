package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

// SetXiaocongDigitalHumanRouter registers read-only resource discovery for the
// digital human task plugin. The caller authenticates with a normal sk- token;
// the upstream member session stays in the bound task-plugin channel.
func SetXiaocongDigitalHumanRouter(router *gin.Engine) {
	group := router.Group("/v1/xiaocong/digital-human")
	group.Use(middleware.RouteTag("relay"), middleware.TokenAuth())
	{
		group.POST("/tts", controller.GetXiaocongDigitalHumanTTS)
		// IndexTTS2 声音克隆（AutoDL.Art ComfyUI）
		group.POST("/indextts", controller.PostXiaocongIndexTTS)
		// 通用 ComfyUI 工作流（如 H3 图生视频-音频同步 自动对口型）
		group.POST("/comfyui/run", controller.PostXiaocongComfyRun)
		group.GET("/comfyui/result", controller.GetXiaocongComfyResult)
		group.GET("/comfyui/status", controller.GetXiaocongComfyStatus)
		// 自有 5090 / 本机 ComfyUI（标准 /prompt + /history 协议，不走额度）
		group.POST("/comfyui/local/run", controller.PostXiaocongLocalComfyRun)
		group.GET("/comfyui/local/result", controller.GetXiaocongLocalComfyResult)
		group.GET("/voices", controller.GetXiaocongDigitalHumanVoices)
		group.GET("/avatars", controller.GetXiaocongDigitalHumanAvatars)
		// 数字人资产护照（查询 / 补录 / 一键异步修复）
		group.GET("/assets", controller.GetXiaocongDigitalHumanAssets)
		group.GET("/assets/:asset_id", controller.GetXiaocongDigitalHumanAsset)
		group.POST("/assets/register", controller.RegisterXiaocongDigitalHumanAsset)
		group.POST("/assets/:asset_id/repair", controller.RepairXiaocongDigitalHumanAsset)
	}

	// 管理员离线预检与批量迁移接口（需要管理员会话鉴权）
	adminGroup := router.Group("/api/xiaocong/digital-human/assets")
	adminGroup.Use(middleware.AdminAuth())
	{
		adminGroup.POST("/migrate", controller.AdminMigrateXiaocongDigitalHumanAssets)
	}
}
