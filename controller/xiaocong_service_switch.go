package controller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// 上游服务开关：给管理员在 xiaocongapi 后台集中开关会「过期/欠费」的上游。
//   - 渠道类（文本模型、数字人、图像）：直接切换 new-api channels.status
//   - AutoDL.Art 的 ComfyUI / IndexTTS2：切换 xiaocong.comfy_enabled 选项
const (
	xiaocongComfyEnabledOption   = "xiaocong.comfy_enabled"
	xiaocongComfyLastErrorOption = "xiaocong.comfy_last_error"
)

type XiaocongServiceChannel struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Type        int    `json:"type"`
	Category    string `json:"category"`
	Models      string `json:"models"`
	BaseURL     string `json:"baseUrl"`
	Enabled     bool   `json:"enabled"`
	Status      int    `json:"status"`
	StatusLabel string `json:"statusLabel"`
}

type XiaocongComfyServiceStatus struct {
	Enabled     bool   `json:"enabled"`
	Configured  bool   `json:"configured"`
	BaseURL     string `json:"baseUrl"`
	LastError   string `json:"lastError"`
	LastErrorAt int64  `json:"lastErrorAt"`
}

func xiaocongComfyServiceEnabled() bool {
	raw := strings.ToLower(strings.TrimSpace(xiaocongOption(xiaocongComfyEnabledOption)))
	return raw != "false" && raw != "0" && raw != "off" && raw != "disabled"
}

func xiaocongComfyLastError() (string, int64) {
	raw := strings.TrimSpace(xiaocongOption(xiaocongComfyLastErrorOption))
	if raw == "" {
		return "", 0
	}
	var record struct {
		Message string `json:"message"`
		At      int64  `json:"at"`
	}
	if err := json.Unmarshal([]byte(raw), &record); err != nil {
		return raw, 0
	}
	return record.Message, record.At
}

func xiaocongComfyRecordLastError(message string, status int) {
	message = strings.TrimSpace(message)
	message = strings.TrimPrefix(message, "<nil>")
	if message == "" {
		return
	}
	raw, err := json.Marshal(map[string]any{
		"message": message,
		"status":  status,
		"at":      time.Now().Unix(),
	})
	if err != nil {
		return
	}
	_ = model.UpdateOption(xiaocongComfyLastErrorOption, string(raw))
}

func xiaocongComfyClearLastError() {
	if strings.TrimSpace(xiaocongOption(xiaocongComfyLastErrorOption)) != "" {
		_ = model.UpdateOption(xiaocongComfyLastErrorOption, "")
	}
}

func xiaocongChannelCategory(channel *model.Channel) string {
	models := strings.ToLower(channel.Models)
	if channel.Type == 61 || strings.Contains(models, "xdh-") || strings.Contains(models, "digital-human") {
		return "digital-human"
	}
	if strings.Contains(models, "imagine") || strings.Contains(models, "gpt-image") || strings.Contains(models, "midjourney") || strings.Contains(models, "flux") || strings.Contains(models, "image-") {
		return "image"
	}
	if strings.Contains(models, "deepseek") || strings.Contains(models, "gpt-") || strings.Contains(models, "mimo") || strings.Contains(models, "claude") || strings.Contains(models, "gemini") {
		return "text"
	}
	return "other"
}

func xiaocongChannelStatusLabel(status int) string {
	switch status {
	case common.ChannelStatusEnabled:
		return "已启用"
	case common.ChannelStatusManuallyDisabled:
		return "已手动停用"
	case common.ChannelStatusAutoDisabled:
		return "异常自动停用"
	default:
		return fmt.Sprintf("状态 %d", status)
	}
}

func xiaocongComfyStatusSnapshot() XiaocongComfyServiceStatus {
	base, token, _ := xiaocongComfyConfig()
	lastError, lastErrorAt := xiaocongComfyLastError()
	return XiaocongComfyServiceStatus{
		Enabled:     xiaocongComfyServiceEnabled(),
		Configured:  base != "" && token != "",
		BaseURL:     base,
		LastError:   lastError,
		LastErrorAt: lastErrorAt,
	}
}

// GetXiaocongServiceSwitches 返回可开关的上游列表与 AutoDL ComfyUI 状态。
// GET /api/xiaocong/service-switches
func GetXiaocongServiceSwitches(c *gin.Context) {
	channels, err := model.GetAllChannels(0, 1000, true, true)
	if err != nil {
		common.ApiErrorMsg(c, "读取渠道列表失败："+err.Error())
		return
	}
	items := make([]XiaocongServiceChannel, 0, len(channels))
	for _, channel := range channels {
		if channel == nil {
			continue
		}
		baseURL := ""
		if channel.BaseURL != nil {
			baseURL = strings.TrimSpace(*channel.BaseURL)
		}
		items = append(items, XiaocongServiceChannel{
			ID:          channel.Id,
			Name:        channel.Name,
			Type:        channel.Type,
			Category:    xiaocongChannelCategory(channel),
			Models:      channel.Models,
			BaseURL:     baseURL,
			Enabled:     channel.Status == common.ChannelStatusEnabled,
			Status:      channel.Status,
			StatusLabel: xiaocongChannelStatusLabel(channel.Status),
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"channels": items,
			"comfyui":  xiaocongComfyStatusSnapshot(),
		},
	})
}

// PostXiaocongServiceSwitchToggle 切换某个上游开关。
// POST /api/xiaocong/service-switches/toggle
// body: {"target":"channel","id":9,"enabled":false} 或 {"target":"comfyui","enabled":false}
func PostXiaocongServiceSwitchToggle(c *gin.Context) {
	var request struct {
		Target  string `json:"target"`
		ID      int    `json:"id"`
		Enabled bool   `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorMsg(c, "请求体不是合法 JSON："+err.Error())
		return
	}
	switch strings.ToLower(strings.TrimSpace(request.Target)) {
	case "comfyui":
		value := "false"
		if request.Enabled {
			value = "true"
		}
		if err := model.UpdateOption(xiaocongComfyEnabledOption, value); err != nil {
			common.ApiErrorMsg(c, "保存 ComfyUI 开关失败："+err.Error())
			return
		}
		if request.Enabled {
			xiaocongComfyClearLastError()
		}
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data": gin.H{
				"comfyui": xiaocongComfyStatusSnapshot(),
			},
		})
	case "channel":
		if request.ID <= 0 {
			common.ApiErrorMsg(c, "渠道 ID 不合法")
			return
		}
		if _, err := model.GetChannelById(request.ID, true); err != nil {
			common.ApiErrorMsg(c, "渠道不存在："+err.Error())
			return
		}
		status := common.ChannelStatusManuallyDisabled
		if request.Enabled {
			status = common.ChannelStatusEnabled
		}
		reason := "小葱上游服务开关：手动停用"
		if request.Enabled {
			reason = "小葱上游服务开关：手动启用"
		}
		model.UpdateChannelStatus(request.ID, "", status, reason)
		channel, err := model.GetChannelById(request.ID, true)
		if err != nil {
			common.ApiErrorMsg(c, "读取更新后的渠道失败："+err.Error())
			return
		}
		baseURL := ""
		if channel.BaseURL != nil {
			baseURL = strings.TrimSpace(*channel.BaseURL)
		}
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data": gin.H{
				"channel": XiaocongServiceChannel{
					ID:          channel.Id,
					Name:        channel.Name,
					Type:        channel.Type,
					Category:    xiaocongChannelCategory(channel),
					Models:      channel.Models,
					BaseURL:     baseURL,
					Enabled:     channel.Status == common.ChannelStatusEnabled,
					Status:      channel.Status,
					StatusLabel: xiaocongChannelStatusLabel(channel.Status),
				},
			},
		})
	default:
		common.ApiErrorMsg(c, "target 只支持 channel 或 comfyui")
	}
}

// GetXiaocongComfyStatus 给客户端配音模块查询 AutoDL ComfyUI 开关是否可用（不暴露后台地址与令牌）。
// GET /v1/xiaocong/digital-human/comfyui/status
func GetXiaocongComfyStatus(c *gin.Context) {
	snapshot := xiaocongComfyStatusSnapshot()
	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"enabled":     snapshot.Enabled,
		"configured":  snapshot.Configured,
		"lastError":   snapshot.LastError,
		"lastErrorAt": snapshot.LastErrorAt,
	})
}
