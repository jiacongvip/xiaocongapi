package controller

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func respondXiaocongAssetError(c *gin.Context, assetErr *service.XiaocongAssetError) {
	status := assetErr.HTTPStatus
	if status == 0 {
		status = http.StatusConflict
	}
	c.JSON(status, gin.H{
		"success":         false,
		"code":            assetErr.Code,
		"message":         assetErr.Message,
		"asset_id":        assetErr.AssetID,
		"channel_id":      assetErr.ChannelID,
		"retry_after_sec": assetErr.RetryAfterSec,
		"action_hint":     assetErr.ActionHint,
		"error": gin.H{
			"code":            assetErr.Code,
			"message":         assetErr.Message,
			"asset_id":        assetErr.AssetID,
			"channel_id":      assetErr.ChannelID,
			"retry_after_sec": assetErr.RetryAfterSec,
			"action_hint":     assetErr.ActionHint,
		},
	})
}

// recordXiaocongClonePassport runs right after a voice_clone / avatar_clone
// task submission succeeds: it mints a permanent dh_assets passport + ready
// dh_asset_bindings row and attaches asset_id to the task response.
func recordXiaocongClonePassport(c *gin.Context, outcome *taskSubmissionOutcome) {
	if c == nil || outcome == nil || outcome.Result == nil || outcome.RelayInfo == nil {
		return
	}
	rawMeta, exists := c.Get(middleware.ContextKeyXiaocongCloneMeta)
	if !exists {
		return
	}
	meta, ok := rawMeta.(*middleware.XiaocongCloneRequestMeta)
	if !ok || meta == nil {
		return
	}
	upstreamID := strings.TrimSpace(outcome.Result.UpstreamTaskID)
	var taskData map[string]any
	if len(outcome.Result.TaskData) > 0 {
		_ = common.Unmarshal(outcome.Result.TaskData, &taskData)
		if taskData != nil {
			key := "model_id"
			if meta.AssetType == model.XiaocongDHAssetTypeVoice {
				key = "voice_id"
			}
			if v := strings.TrimSpace(fmt.Sprint(taskData[key])); v != "" && v != "<nil>" {
				upstreamID = v
			}
		}
	}
	if upstreamID == "" {
		return
	}

	asset, err := service.RecordXiaocongClonedAsset(c.Request.Context(), struct {
		UserID          int
		AssetType       string
		Name            string
		ModelCode       string
		SourceURL       string
		SourceSHA256    string
		CloneParams     service.XiaocongCloneParams
		ChannelID       int
		ChannelKey      string
		UpstreamAssetID string
		UpstreamTaskID  string
	}{
		UserID:          meta.UserID,
		AssetType:       meta.AssetType,
		Name:            meta.Name,
		ModelCode:       meta.ModelCode,
		SourceURL:       meta.SourceURL,
		SourceSHA256:    meta.SourceSHA256,
		CloneParams:     meta.CloneParams,
		ChannelID:       outcome.RelayInfo.ChannelId,
		ChannelKey:      outcome.RelayInfo.ApiKey,
		UpstreamAssetID: upstreamID,
		UpstreamTaskID:  outcome.Result.UpstreamTaskID,
	})
	if err != nil || asset == nil {
		return
	}

	// Enrich persisted task data and immediate client response with permanent asset_id.
	if taskData == nil {
		taskData = map[string]any{}
	}
	taskData["asset_id"] = asset.AssetID
	if outcome.Task != nil {
		if encoded, marshalErr := common.Marshal(taskData); marshalErr == nil {
			outcome.Task.Data = encoded
			_ = outcome.Task.Update()
		}
	}
	if respMap, ok := outcome.Result.ClientResponse.(map[string]any); ok && respMap != nil {
		respMap["asset_id"] = asset.AssetID
	}
}

// GetXiaocongDigitalHumanAssets lists the caller's permanent asset passports
// together with their channel bindings (ready / cloning / failed).
func GetXiaocongDigitalHumanAssets(c *gin.Context) {
	userID := c.GetInt("id")
	assetType := strings.TrimSpace(c.Query("type"))
	items, err := model.ListXiaocongDHAssetsByUser(userID, assetType)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	views := make([]gin.H, 0, len(items))
	for i := range items {
		bindings, _ := model.ListXiaocongDHBindingsByAssetID(items[i].AssetID)
		views = append(views, gin.H{
			"asset_id":      items[i].AssetID,
			"type":          items[i].Type,
			"name":          items[i].Name,
			"model_code":    items[i].ModelCode,
			"source_url":    items[i].SourceURL,
			"source_status": items[i].SourceStatus,
			"last_used_at":  items[i].LastUsedAt,
			"created_at":    items[i].CreatedAt,
			"updated_at":    items[i].UpdatedAt,
			"bindings":      bindings,
		})
	}
	common.ApiSuccess(c, gin.H{"assets": views})
}

// GetXiaocongDigitalHumanAsset returns a single asset passport and its bindings
// so the client UI can poll repair progress (cloning -> ready / failed).
func GetXiaocongDigitalHumanAsset(c *gin.Context) {
	userID := c.GetInt("id")
	assetID := strings.TrimSpace(c.Param("asset_id"))
	if assetID == "" {
		common.ApiErrorMsg(c, "asset_id is required")
		return
	}
	asset, err := model.GetXiaocongDHAssetByAssetID(assetID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if asset == nil || (userID > 0 && asset.UserId != userID) {
		respondXiaocongAssetError(c, &service.XiaocongAssetError{
			HTTPStatus: http.StatusNotFound,
			Code:       service.XiaocongAssetErrNotFound,
			AssetID:    assetID,
			Message:    "未找到对应的数字人资产护照",
		})
		return
	}
	bindings, _ := model.ListXiaocongDHBindingsByAssetID(asset.AssetID)
	common.ApiSuccess(c, gin.H{
		"asset":    asset,
		"bindings": bindings,
	})
}

// RegisterXiaocongDigitalHumanAsset backfills a legacy asset (or registers a
// source material URL) into dh_assets and optionally records its current
// upstream binding.
func RegisterXiaocongDigitalHumanAsset(c *gin.Context) {
	userID := c.GetInt("id")
	var req struct {
		Type            string                      `json:"type"`
		Name            string                      `json:"name"`
		ModelCode       string                      `json:"model_code"`
		SourceURL       string                      `json:"source_url"`
		UpstreamAssetID string                      `json:"upstream_asset_id"`
		ChannelID       int                         `json:"channel_id"`
		CloneParams     service.XiaocongCloneParams `json:"clone_params"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	assetType := strings.TrimSpace(req.Type)
	if assetType != model.XiaocongDHAssetTypeVoice && assetType != model.XiaocongDHAssetTypeAvatar {
		common.ApiErrorMsg(c, "type must be voice or avatar")
		return
	}
	sourceURL := strings.TrimSpace(req.SourceURL)
	shaHex := ""
	if sourceURL != "" {
		archivedURL, computedHash, _ := service.EnsureXiaocongSourceInOwnOSS(c.Request.Context(), sourceURL, req.Name)
		if archivedURL != "" {
			sourceURL = archivedURL
		}
		shaHex = computedHash
	}
	paramsRaw, _ := common.Marshal(req.CloneParams)
	sourceStatus := model.XiaocongDHSourceStatusLegacyMissing
	if sourceURL != "" {
		sourceStatus = model.XiaocongDHSourceStatusReady
	}
	asset := &model.XiaocongDHAsset{
		AssetID:         model.NewXiaocongDHAssetID(assetType),
		UserId:          userID,
		Type:            assetType,
		Name:            strings.TrimSpace(req.Name),
		ModelCode:       strings.TrimSpace(req.ModelCode),
		SourceURL:       sourceURL,
		SourceSHA256:    shaHex,
		SourceStatus:    sourceStatus,
		CloneParamsJSON: string(paramsRaw),
	}
	if err := model.CreateXiaocongDHAsset(asset); err != nil {
		common.ApiError(c, err)
		return
	}
	if strings.TrimSpace(req.UpstreamAssetID) != "" && req.ChannelID > 0 {
		appID := ""
		if ch, chErr := model.GetChannelById(req.ChannelID, true); chErr == nil && ch != nil {
			appID, _, _ = service.SplitXiaocongNiwaaiKey(ch.Key)
		}
		_ = model.MarkXiaocongDHBindingReady(asset.AssetID, req.ChannelID, appID, strings.TrimSpace(req.UpstreamAssetID), "")
	}
	common.ApiSuccess(c, gin.H{"asset": asset})
}

// RepairXiaocongDigitalHumanAsset triggers a non-blocking, zero-user-billing
// async re-clone for an asset onto the requested (or highest-priority enabled)
// NiwaAI channel.
func RepairXiaocongDigitalHumanAsset(c *gin.Context) {
	userID := c.GetInt("id")
	assetID := strings.TrimSpace(c.Param("asset_id"))
	asset, err := model.GetXiaocongDHAssetByAssetID(assetID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if asset == nil || (userID > 0 && asset.UserId != userID) {
		respondXiaocongAssetError(c, &service.XiaocongAssetError{
			HTTPStatus: http.StatusNotFound,
			Code:       service.XiaocongAssetErrNotFound,
			AssetID:    assetID,
			Message:    "未找到对应的数字人资产护照",
		})
		return
	}
	if asset.SourceStatus != model.XiaocongDHSourceStatusReady || strings.TrimSpace(asset.SourceURL) == "" {
		respondXiaocongAssetError(c, &service.XiaocongAssetError{
			HTTPStatus: http.StatusConflict,
			Code:       service.XiaocongAssetErrLegacyNoSource,
			AssetID:    asset.AssetID,
			Message:    "该资产没有留存源素材，无法自动修复，请重新上传素材克隆",
			ActionHint: "reclone_upload",
		})
		return
	}

	var req struct {
		TargetChannelID int `json:"target_channel_id"`
	}
	_ = common.DecodeJson(c.Request.Body, &req)

	var targetChannel *model.Channel
	if req.TargetChannelID > 0 {
		ch, chErr := service.FindXiaocongNiwaaiChannelByID(req.TargetChannelID)
		if chErr != nil {
			common.ApiError(c, chErr)
			return
		}
		targetChannel = ch
	} else {
		channels, chErr := service.ListEnabledXiaocongNiwaaiChannels()
		if chErr != nil || len(channels) == 0 {
			respondXiaocongAssetError(c, &service.XiaocongAssetError{
				HTTPStatus: http.StatusServiceUnavailable,
				Code:       service.XiaocongAssetErrChannelUnavail,
				Message:    "当前没有可用的数字人上游渠道",
			})
			return
		}
		targetChannel = channels[0]
	}

	existing, _ := model.GetXiaocongDHAssetBinding(asset.AssetID, targetChannel.Id)
	if existing != nil && existing.Status == model.XiaocongDHBindingStatusReady && strings.TrimSpace(existing.UpstreamAssetID) != "" {
		common.ApiSuccess(c, gin.H{
			"asset_id":   asset.AssetID,
			"channel_id": targetChannel.Id,
			"status":     model.XiaocongDHBindingStatusReady,
			"started":    false,
		})
		return
	}

	started, triggerErr := service.TriggerAsyncXiaocongAssetReclone(asset, targetChannel)
	if triggerErr != nil {
		common.ApiError(c, triggerErr)
		return
	}
	retrySec := 15
	if asset.Type == model.XiaocongDHAssetTypeAvatar {
		retrySec = 45
	}
	common.ApiSuccess(c, gin.H{
		"asset_id":        asset.AssetID,
		"channel_id":      targetChannel.Id,
		"status":          model.XiaocongDHBindingStatusCloning,
		"started":         started,
		"retry_after_sec": retrySec,
	})
}

// AdminMigrateXiaocongDigitalHumanAssets runs precheck (dry_run=true) or
// offline rate-limited batch migration of active assets onto target_channel_id.
func AdminMigrateXiaocongDigitalHumanAssets(c *gin.Context) {
	var req service.XiaocongAssetMigrateRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	if req.TargetChannelID <= 0 {
		common.ApiErrorMsg(c, "target_channel_id is required")
		return
	}
	report, err := service.MigrateXiaocongAssetsToChannel(c.Request.Context(), req)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, report)
}
