package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

const (
	XiaocongDigitalHumanPluginKey = "xiaocong-digital-human"

	XiaocongAssetErrLegacyNoSource    = "ASSET_LEGACY_NO_SOURCE"
	XiaocongAssetErrRecloning         = "ASSET_RECLONING"
	XiaocongAssetErrRecloneFailed     = "ASSET_RECLONE_FAILED"
	XiaocongAssetErrChannelUnavail    = "ASSET_CHANNEL_UNAVAILABLE"
	XiaocongAssetErrNotFound          = "ASSET_NOT_FOUND"
	xiaocongAssetSourceArchiveMaxSize = 100 << 20 // 100 MB
)

// XiaocongAssetError is a structured gateway error returned to clients so UI
// can preserve form state, show repair progress, or guide re-cloning.
type XiaocongAssetError struct {
	HTTPStatus    int    `json:"-"`
	Code          string `json:"code"`
	Message       string `json:"message"`
	AssetID       string `json:"asset_id,omitempty"`
	ChannelID     int    `json:"channel_id,omitempty"`
	RetryAfterSec int    `json:"retry_after_sec,omitempty"`
	ActionHint    string `json:"action_hint,omitempty"`
}

func (e *XiaocongAssetError) Error() string {
	return e.Message
}

type XiaocongCloneParams struct {
	Sex          int    `json:"sex,omitempty"`
	Language     string `json:"language,omitempty"`
	Description  string `json:"description,omitempty"`
	Text         string `json:"text,omitempty"`
	MinimaxModel string `json:"minimax_model,omitempty"`
}

type ResolvedXiaocongAsset struct {
	Asset           *model.XiaocongDHAsset
	Channel         *model.Channel
	UpstreamAssetID string
	PassportID      string
	IsPublic        bool
}

// IsNiwaaiAssetNotFoundError detects upstream NiwaAI errors indicating the
// referenced voice_id or model_id does not exist in the current appId.
func IsNiwaaiAssetNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(err.Error()))
	if msg == "" {
		return false
	}
	patterns := []string{
		"不存在",
		"找不到",
		"未找到",
		"无效的声音",
		"无效的音色",
		"无效的模型",
		"无效的形象",
		"not exist",
		"not found",
		"invalid voice",
		"invalid model",
	}
	for _, p := range patterns {
		if strings.Contains(msg, p) {
			return true
		}
	}
	return false
}

func SplitXiaocongNiwaaiKey(key string) (string, string, error) {
	parts := strings.SplitN(strings.TrimSpace(key), "|", 3)
	if len(parts) != 3 || parts[0] != "niwaai" {
		return "", "", fmt.Errorf("NiwaAI channel key must be niwaai|appId|secret")
	}
	appID := strings.TrimSpace(parts[1])
	secret := strings.TrimSpace(parts[2])
	if appID == "" || secret == "" {
		return "", "", fmt.Errorf("NiwaAI channel key has an empty appId or secret")
	}
	return appID, secret, nil
}

// ListEnabledXiaocongNiwaaiChannels returns all enabled NiwaAI task-plugin
// channels ordered by priority DESC, id DESC (newest/highest priority first).
func ListEnabledXiaocongNiwaaiChannels() ([]*model.Channel, error) {
	channels, err := model.GetChannelsByType(0, 200, true, constant.ChannelTypeTaskPlugin)
	if err != nil {
		return nil, fmt.Errorf("list task plugin channels: %w", err)
	}
	out := make([]*model.Channel, 0)
	for _, ch := range channels {
		if ch == nil || ch.Status != 1 {
			continue
		}
		if strings.TrimSpace(ch.GetSetting().TaskPluginKey) != XiaocongDigitalHumanPluginKey {
			continue
		}
		full, lookupErr := model.GetChannelById(ch.Id, true)
		if lookupErr != nil || full == nil || full.Status != 1 {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(full.Key), "niwaai|") {
			out = append(out, full)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi := out[i].GetPriority()
		pj := out[j].GetPriority()
		if pi != pj {
			return pi > pj
		}
		return out[i].Id > out[j].Id
	})
	return out, nil
}

func FindXiaocongNiwaaiChannelByID(channelID int) (*model.Channel, error) {
	if channelID <= 0 {
		return nil, fmt.Errorf("invalid channel_id")
	}
	full, err := model.GetChannelById(channelID, true)
	if err != nil || full == nil {
		return nil, fmt.Errorf("channel %d not found", channelID)
	}
	if full.Status != 1 {
		return nil, fmt.Errorf("channel %d is disabled", channelID)
	}
	if !strings.HasPrefix(strings.TrimSpace(full.Key), "niwaai|") {
		return nil, fmt.Errorf("channel %d is not a NiwaAI direct channel", channelID)
	}
	return full, nil
}

// EnsureXiaocongSourceInOwnOSS archives a clone source audio/video URL into our
// own Qiniu OSS bucket under dh-asset-sources/ so future account migrations can
// always re-clone from durable storage. If already hosted on our Qiniu domain
// or if Qiniu is unconfigured, it returns the original URL without blocking.
func EnsureXiaocongSourceInOwnOSS(ctx context.Context, sampleURL, filename string) (finalURL string, sha256Hex string, archived bool) {
	sampleURL = strings.TrimSpace(sampleURL)
	if sampleURL == "" {
		return "", "", false
	}
	cfg := system_setting.GetQiniuConfig()
	if !cfg.Configured() {
		return sampleURL, "", false
	}
	publicBase := strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	if publicBase != "" && strings.HasPrefix(sampleURL, publicBase+"/") {
		return sampleURL, "", true
	}
	parsed, err := url.Parse(sampleURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return sampleURL, "", false
	}

	dlCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, sampleURL, nil)
	if err != nil {
		return sampleURL, "", false
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil || resp == nil {
		return sampleURL, "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return sampleURL, "", false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, xiaocongAssetSourceArchiveMaxSize+1))
	if err != nil || len(data) == 0 || len(data) > xiaocongAssetSourceArchiveMaxSize {
		return sampleURL, "", false
	}
	sum := sha256.Sum256(data)
	hashHex := hex.EncodeToString(sum[:])

	contentType := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if strings.TrimSpace(filename) == "" {
		filename = filepath.Base(parsed.Path)
		if filename == "" || filename == "/" || filename == "." {
			filename = "clone-source"
		}
	}
	uploaded, err := UploadToQiniuIn(dlCtx, cfg, "dh-asset-sources", filename, contentType, data)
	if err != nil || uploaded == nil || strings.TrimSpace(uploaded.URL) == "" {
		return sampleURL, hashHex, false
	}
	return uploaded.URL, hashHex, true
}

// RecordXiaocongClonedAsset creates (or reuses) a permanent asset passport and
// records its ready binding on the channel that performed the clone.
func RecordXiaocongClonedAsset(ctx context.Context, input struct {
	UserID          int
	AssetType       string
	Name            string
	ModelCode       string
	SourceURL       string
	SourceSHA256    string
	CloneParams     XiaocongCloneParams
	ChannelID       int
	ChannelKey      string
	UpstreamAssetID string
	UpstreamTaskID  string
}) (*model.XiaocongDHAsset, error) {
	if model.DB == nil {
		return nil, nil
	}
	upstreamID := strings.TrimSpace(input.UpstreamAssetID)
	if upstreamID == "" || input.ChannelID <= 0 {
		return nil, fmt.Errorf("missing upstream asset id or channel id")
	}
	appID, _, _ := SplitXiaocongNiwaaiKey(input.ChannelKey)

	// Reuse existing passport if this upstream asset was already recorded.
	existing, _, _ := model.FindXiaocongDHAssetByUpstreamID(input.UserID, input.AssetType, upstreamID)
	if existing != nil {
		_ = model.MarkXiaocongDHBindingReady(existing.AssetID, input.ChannelID, appID, upstreamID, input.UpstreamTaskID)
		return existing, nil
	}

	sourceURL := strings.TrimSpace(input.SourceURL)
	shaHex := strings.TrimSpace(input.SourceSHA256)
	if sourceURL != "" && shaHex == "" {
		archivedURL, computedHash, _ := EnsureXiaocongSourceInOwnOSS(ctx, sourceURL, input.Name)
		if archivedURL != "" {
			sourceURL = archivedURL
		}
		if computedHash != "" {
			shaHex = computedHash
		}
	}
	paramsRaw, _ := common.Marshal(input.CloneParams)
	sourceStatus := model.XiaocongDHSourceStatusLegacyMissing
	if sourceURL != "" {
		sourceStatus = model.XiaocongDHSourceStatusReady
	}
	asset := &model.XiaocongDHAsset{
		AssetID:         model.NewXiaocongDHAssetID(input.AssetType),
		UserId:          input.UserID,
		Type:            input.AssetType,
		Name:            strings.TrimSpace(input.Name),
		ModelCode:       strings.TrimSpace(input.ModelCode),
		SourceURL:       sourceURL,
		SourceSHA256:    shaHex,
		SourceStatus:    sourceStatus,
		CloneParamsJSON: string(paramsRaw),
	}
	if err := model.CreateXiaocongDHAsset(asset); err != nil {
		return nil, err
	}
	if err := model.MarkXiaocongDHBindingReady(asset.AssetID, input.ChannelID, appID, upstreamID, input.UpstreamTaskID); err != nil {
		return asset, err
	}
	return asset, nil
}

// ResolveXiaocongAssetForRequest resolves either an internal passport ID
// (ast_v_* / ast_a_*) or a legacy raw upstream ID to a ready (channel,
// upstream_asset_id) pair using affinity routing.
//
// If the asset exists in dh_assets but has no ready binding on any enabled
// channel:
//   - when source material is missing -> returns ASSET_LEGACY_NO_SOURCE (409)
//   - when source material is ready   -> triggers lock-protected, zero-billing
//     async re-clone and immediately returns ASSET_RECLONING (409) so the HTTP
//     request never blocks on slow upstream cloning.
func ResolveXiaocongAssetForRequest(ctx context.Context, userID int, assetType, rawID string) (*ResolvedXiaocongAsset, *XiaocongAssetError) {
	id := strings.TrimSpace(rawID)
	if id == "" {
		return nil, nil
	}
	channels, err := ListEnabledXiaocongNiwaaiChannels()
	if err != nil || len(channels) == 0 {
		return nil, &XiaocongAssetError{
			HTTPStatus: http.StatusServiceUnavailable,
			Code:       XiaocongAssetErrChannelUnavail,
			Message:    "当前没有可用的数字人上游渠道，请联系管理员检查 NiwaAI 渠道配置",
		}
	}

	var asset *model.XiaocongDHAsset
	if model.IsXiaocongDHAssetID(id) {
		found, lookupErr := model.GetXiaocongDHAssetByAssetID(id)
		if lookupErr != nil || found == nil {
			return nil, &XiaocongAssetError{
				HTTPStatus: http.StatusNotFound,
				Code:       XiaocongAssetErrNotFound,
				AssetID:    id,
				Message:    "未找到对应的数字人资产护照，请重新选择或重新克隆",
				ActionHint: "reclone",
			}
		}
		if userID > 0 && found.UserId != userID {
			return nil, &XiaocongAssetError{
				HTTPStatus: http.StatusNotFound,
				Code:       XiaocongAssetErrNotFound,
				AssetID:    id,
				Message:    "无权使用该数字人资产",
			}
		}
		asset = found
	} else {
		// Legacy desktop client passing raw upstream voice_id / model_id:
		// check if we already have a passport binding for it.
		found, _, _ := model.FindXiaocongDHAssetByUpstreamID(userID, assetType, id)
		if found == nil {
			// Unknown legacy raw ID — pass through to primary channel for backwards
			// compatibility; if upstream rejects with "不存在", caller maps it to
			// ASSET_LEGACY_NO_SOURCE.
			return &ResolvedXiaocongAsset{
				Channel:         channels[0],
				UpstreamAssetID: id,
			}, nil
		}
		asset = found
	}

	model.TouchXiaocongDHAssetUsed(asset.AssetID)

	// Affinity routing: pick any enabled channel where this asset is already ready.
	bindings, _ := model.ListXiaocongDHBindingsByAssetID(asset.AssetID)
	for _, ch := range channels {
		for _, b := range bindings {
			if b.ChannelId == ch.Id && b.Status == model.XiaocongDHBindingStatusReady && strings.TrimSpace(b.UpstreamAssetID) != "" {
				return &ResolvedXiaocongAsset{
					Asset:           asset,
					Channel:         ch,
					UpstreamAssetID: strings.TrimSpace(b.UpstreamAssetID),
					PassportID:      asset.AssetID,
				}, nil
			}
		}
	}

	// No enabled channel has a ready binding.
	if asset.SourceStatus != model.XiaocongDHSourceStatusReady || strings.TrimSpace(asset.SourceURL) == "" {
		return nil, &XiaocongAssetError{
			HTTPStatus: http.StatusConflict,
			Code:       XiaocongAssetErrLegacyNoSource,
			AssetID:    asset.AssetID,
			Message:    "该资产为早期克隆记录且未留存源素材，上游账号切换后已失效，请重新上传素材克隆（表单内容已保留）",
			ActionHint: "reclone_upload",
		}
	}

	targetChannel := channels[0]
	nowUnix := time.Now().Unix()
	for _, b := range bindings {
		if b.ChannelId == targetChannel.Id && b.Status == model.XiaocongDHBindingStatusFailed && strings.TrimSpace(b.LastError) != "" {
			// Surface recent failure reason directly instead of silently clearing last_error and looping forever.
			if nowUnix-b.UpdatedAt < 300 {
				return nil, &XiaocongAssetError{
					HTTPStatus: http.StatusConflict,
					Code:       XiaocongAssetErrRecloneFailed,
					AssetID:    asset.AssetID,
					ChannelID:  targetChannel.Id,
					Message:    fmt.Sprintf("该克隆资产自动同步至当前上游账号失败：%s（请稍后重试或重新上传素材克隆）", strings.TrimSpace(b.LastError)),
					ActionHint: "reclone_upload",
				}
			}
		}
	}
	retrySec := 15
	if asset.Type == model.XiaocongDHAssetTypeAvatar {
		retrySec = 45
	}
	if _, triggerErr := TriggerAsyncXiaocongAssetReclone(asset, targetChannel); triggerErr != nil {
		return nil, &XiaocongAssetError{
			HTTPStatus: http.StatusConflict,
			Code:       XiaocongAssetErrRecloneFailed,
			AssetID:    asset.AssetID,
			ChannelID:  targetChannel.Id,
			Message:    fmt.Sprintf("启动克隆资产自动同步失败：%s", triggerErr.Error()),
			ActionHint: "reclone_upload",
		}
	}
	return nil, &XiaocongAssetError{
		HTTPStatus:    http.StatusConflict,
		Code:          XiaocongAssetErrRecloning,
		AssetID:       asset.AssetID,
		ChannelID:     targetChannel.Id,
		RetryAfterSec: retrySec,
		Message:       "正在将该克隆资产自动同步至当前上游账号（不产生额外克隆费用），请稍候重试",
		ActionHint:    "poll_and_retry",
	}
}

// TriggerAsyncXiaocongAssetReclone acquires the atomic per-(asset_id, channel_id)
// lock and launches an internal, zero-user-billing background clone into
// targetChannel. Returns started=true if this call acquired the lock.
func TriggerAsyncXiaocongAssetReclone(asset *model.XiaocongDHAsset, targetChannel *model.Channel) (started bool, err error) {
	if asset == nil || targetChannel == nil {
		return false, fmt.Errorf("asset and targetChannel are required")
	}
	if asset.SourceStatus != model.XiaocongDHSourceStatusReady || strings.TrimSpace(asset.SourceURL) == "" {
		return false, fmt.Errorf("asset %s has no durable source_url", asset.AssetID)
	}
	appID, _, keyErr := SplitXiaocongNiwaaiKey(targetChannel.Key)
	if keyErr != nil {
		return false, keyErr
	}
	acquired, _, lockErr := model.AcquireXiaocongDHBindingCloneLock(asset.AssetID, targetChannel.Id, appID, 300)
	if lockErr != nil {
		return false, lockErr
	}
	if !acquired {
		return false, nil
	}
	assetCopy := *asset
	channelCopy := *targetChannel
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		_ = ExecuteInternalXiaocongAssetReclone(bgCtx, &assetCopy, &channelCopy)
	}()
	return true, nil
}

// ExecuteInternalXiaocongAssetReclone performs the actual internal (no user
// billing) NiwaAI voice/avatar clone for an asset onto targetChannel and
// updates dh_asset_bindings.
func ExecuteInternalXiaocongAssetReclone(ctx context.Context, asset *model.XiaocongDHAsset, targetChannel *model.Channel) error {
	baseURL := ""
	if targetChannel.BaseURL != nil {
		baseURL = strings.TrimRight(strings.TrimSpace(*targetChannel.BaseURL), "/")
	}
	if baseURL == "" {
		err := fmt.Errorf("target NiwaAI channel %d has empty base_url", targetChannel.Id)
		_ = model.MarkXiaocongDHBindingFailed(asset.AssetID, targetChannel.Id, err.Error())
		return err
	}
	appID, secret, err := SplitXiaocongNiwaaiKey(targetChannel.Key)
	if err != nil {
		_ = model.MarkXiaocongDHBindingFailed(asset.AssetID, targetChannel.Id, err.Error())
		return err
	}

	var params XiaocongCloneParams
	if strings.TrimSpace(asset.CloneParamsJSON) != "" {
		_ = common.Unmarshal([]byte(asset.CloneParamsJSON), &params)
	}
	path, body, buildErr := buildInternalNiwaaiCloneRequest(asset, params)
	if buildErr != nil {
		common.SysError(common.LogText("xiaocong dh asset reclone build failed asset=%s channel=%d: %s", asset.AssetID, targetChannel.Id, buildErr.Error()))
		_ = model.MarkXiaocongDHBindingFailed(asset.AssetID, targetChannel.Id, buildErr.Error())
		return buildErr
	}

	envelope, callErr := callNiwaaiInternal(ctx, baseURL, appID, secret, http.MethodPost, path, body)
	if callErr != nil {
		common.SysError(common.LogText("xiaocong dh asset reclone upstream failed asset=%s channel=%d path=%s: %s", asset.AssetID, targetChannel.Id, path, callErr.Error()))
		_ = model.MarkXiaocongDHBindingFailed(asset.AssetID, targetChannel.Id, callErr.Error())
		return callErr
	}

	upstreamID := extractNiwaaiClonedID(asset.Type, envelope["data"])
	if upstreamID == "" {
		err := fmt.Errorf("NiwaAI re-clone returned no asset id")
		common.SysError(common.LogText("xiaocong dh asset reclone empty id asset=%s channel=%d", asset.AssetID, targetChannel.Id))
		_ = model.MarkXiaocongDHBindingFailed(asset.AssetID, targetChannel.Id, err.Error())
		return err
	}
	return model.MarkXiaocongDHBindingReady(asset.AssetID, targetChannel.Id, appID, upstreamID, upstreamID)
}

func buildInternalNiwaaiCloneRequest(asset *model.XiaocongDHAsset, params XiaocongCloneParams) (string, map[string]any, error) {
	sampleURL := strings.TrimSpace(asset.SourceURL)
	if sampleURL == "" {
		return "", nil, fmt.Errorf("missing source_url")
	}
	name := strings.TrimSpace(asset.Name)
	sex := params.Sex
	if sex != 2 {
		sex = 1
	}
	modelCode := strings.ToUpper(strings.TrimSpace(asset.ModelCode))
	lang := strings.TrimSpace(params.Language)
	if lang == "" {
		lang = "zh"
	}

	if asset.Type == model.XiaocongDHAssetTypeVoice {
		if name == "" {
			name = "我的声音"
		}
		switch modelCode {
		case "MAX":
			minimaxModel := strings.TrimSpace(params.MinimaxModel)
			if minimaxModel == "" {
				minimaxModel = "speech-2.8-hd"
			}
			text := strings.TrimSpace(params.Text)
			if text == "" {
				text = "您好，很高兴为您提供配音服务。"
			}
			return "/openapi/figure/maxVoiceClone", map[string]any{
				"voice_service_code": "Max",
				"voice_url":          sampleURL,
				"sex":                sex,
				"voice_name":         name,
				"prompt_audio_url":   sampleURL,
				"text":               text,
				"model":              minimaxModel,
			}, nil
		case "NWMAX":
			promptText := strings.TrimSpace(params.Text)
			if promptText == "" {
				promptText = "您好，很高兴为您提供配音服务。"
			}
			return "/openapi/figure/NWMaxClone", map[string]any{
				"voice_service_code": "NWMax",
				"voice_name":         name,
				"sex":                sex,
				"model":              strings.TrimSpace(params.MinimaxModel),
				"input": map[string]any{
					"audio_url": sampleURL,
					"clone_prompt": map[string]any{
						"prompt_audio": sampleURL,
						"prompt_text":  promptText,
					},
					"text":                     promptText,
					"need_noise_reduction":     0,
					"need_volume_normalization": 0,
					"aigc_watermark":           0,
				},
			}, nil
		case "PRO":
			desc := strings.TrimSpace(params.Description)
			if desc == "" {
				desc = name
			}
			return "/openapi/figure/voiceClone", map[string]any{
				"voice_service_code": "Pro",
				"voice_name":         name,
				"voice_url":          sampleURL,
				"description":        desc,
				"sex":                sex,
			}, nil
		default:
			return "/openapi/figure/proVoiceClone", map[string]any{
				"voice_service_code":      "SPro",
				"url":                     sampleURL,
				"sex":                     sex,
				"prefix":                  name,
				"target_model":            "cosyvoice-v3.5-flash",
				"language_hints":          []string{lang},
				"max_prompt_audio_length": 25,
				"enable_preprocess":       true,
			}, nil
		}
	}

	if modelCode == "XPRO" {
		return "", nil, fmt.Errorf("XPro image avatar does not require upstream clone")
	}
	if name == "" {
		name = "我的数字人"
	}
	platformCode := strings.TrimSpace(asset.ModelCode)
	if platformCode == "" {
		platformCode = "VPro"
	}
	return "/openapi/video/clone", map[string]any{
		"sex":           sex,
		"name":          name,
		"platform_code": platformCode,
		"video_oss_url": sampleURL,
	}, nil
}

func extractNiwaaiClonedID(assetType string, data any) string {
	switch typed := data.(type) {
	case map[string]any:
		keys := []string{"model_id", "profile_id", "id"}
		if assetType == model.XiaocongDHAssetTypeVoice {
			keys = []string{"voice_id", "profile_id", "id"}
		}
		for _, k := range keys {
			v := strings.TrimSpace(fmt.Sprint(typed[k]))
			if v != "" && v != "<nil>" {
				return v
			}
		}
	default:
		v := strings.TrimSpace(fmt.Sprint(data))
		if v != "" && v != "<nil>" {
			return v
		}
	}
	return ""
}

func callNiwaaiInternal(ctx context.Context, baseURL, appID, secret, method, path string, payload map[string]any) (map[string]any, error) {
	timestamp := time.Now().Unix()
	content := "appId=" + appID + "&timestamp=" + strconv.FormatInt(timestamp, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(content))
	sign := hex.EncodeToString(mac.Sum(nil))
	var body io.Reader
	if method != http.MethodGet {
		raw, err := common.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("encode NiwaAI request: %w", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("build NiwaAI request: %w", err)
	}
	req.Header.Set("appId", appID)
	req.Header.Set("timestamp", strconv.FormatInt(timestamp, 10))
	req.Header.Set("sign", sign)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("NiwaAI internal request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read NiwaAI response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("NiwaAI internal request failed (HTTP %d)", resp.StatusCode)
	}
	var envelope map[string]any
	if err = common.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("decode NiwaAI response: %w", err)
	}
	code := fmt.Sprint(envelope["code"])
	if code != "1" && code != "200" {
		msg := strings.TrimSpace(fmt.Sprint(envelope["msg"]))
		if msg == "" || msg == "<nil>" {
			msg = "NiwaAI internal clone failed"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return envelope, nil
}

type XiaocongAssetMigrateRequest struct {
	TargetChannelID int    `json:"target_channel_id"`
	ActiveDays      int    `json:"active_days"` // default 30; 0 = all assets
	AssetType       string `json:"asset_type"`  // optional: "voice" | "avatar"
	Limit           int    `json:"limit"`       // default 200
	DryRun          bool   `json:"dry_run"`
}

type XiaocongAssetMigrateFailure struct {
	AssetID string `json:"asset_id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Error   string `json:"error"`
}

type XiaocongAssetMigrateReport struct {
	TargetChannelID int                           `json:"target_channel_id"`
	TargetAppID     string                        `json:"target_app_id"`
	DryRun          bool                          `json:"dry_run"`
	ActiveDays      int                           `json:"active_days"`
	TotalCandidates int                           `json:"total_candidates"`
	AlreadyReady    int                           `json:"already_ready"`
	LegacyNoSource  int                           `json:"legacy_no_source"`
	NeedMigration   int                           `json:"need_migration"`
	Migrated        int                           `json:"migrated"`
	SkippedCloning  int                           `json:"skipped_cloning"`
	Failed          []XiaocongAssetMigrateFailure `json:"failed"`
}

// MigrateXiaocongAssetsToChannel performs precheck (dry_run=true) or
// rate-limited, resume-safe offline migration of active assets to targetChannel.
func MigrateXiaocongAssetsToChannel(ctx context.Context, req XiaocongAssetMigrateRequest) (*XiaocongAssetMigrateReport, error) {
	ch, err := FindXiaocongNiwaaiChannelByID(req.TargetChannelID)
	if err != nil {
		return nil, err
	}
	appID, _, err := SplitXiaocongNiwaaiKey(ch.Key)
	if err != nil {
		return nil, err
	}
	activeDays := req.ActiveDays
	if activeDays < 0 {
		activeDays = 30
	}
	var sinceUnix int64
	if activeDays > 0 {
		sinceUnix = time.Now().AddDate(0, 0, -activeDays).Unix()
	}
	limit := req.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	assets, err := model.ListActiveXiaocongDHAssetsForMigration(sinceUnix, req.AssetType, limit)
	if err != nil {
		return nil, err
	}

	report := &XiaocongAssetMigrateReport{
		TargetChannelID: ch.Id,
		TargetAppID:     appID,
		DryRun:          req.DryRun,
		ActiveDays:      activeDays,
		TotalCandidates: len(assets),
		Failed:          make([]XiaocongAssetMigrateFailure, 0),
	}

	for i := range assets {
		asset := assets[i]
		existing, _ := model.GetXiaocongDHAssetBinding(asset.AssetID, ch.Id)
		if existing != nil && existing.Status == model.XiaocongDHBindingStatusReady && strings.TrimSpace(existing.UpstreamAssetID) != "" {
			report.AlreadyReady++
			continue
		}
		if asset.SourceStatus != model.XiaocongDHSourceStatusReady || strings.TrimSpace(asset.SourceURL) == "" {
			report.LegacyNoSource++
			continue
		}
		report.NeedMigration++
		if req.DryRun {
			continue
		}
		acquired, _, lockErr := model.AcquireXiaocongDHBindingCloneLock(asset.AssetID, ch.Id, appID, 300)
		if lockErr != nil {
			report.Failed = append(report.Failed, XiaocongAssetMigrateFailure{
				AssetID: asset.AssetID, Name: asset.Name, Type: asset.Type, Error: lockErr.Error(),
			})
			continue
		}
		if !acquired {
			report.SkippedCloning++
			continue
		}
		if err := ExecuteInternalXiaocongAssetReclone(ctx, &asset, ch); err != nil {
			report.Failed = append(report.Failed, XiaocongAssetMigrateFailure{
				AssetID: asset.AssetID, Name: asset.Name, Type: asset.Type, Error: err.Error(),
			})
			continue
		}
		report.Migrated++
		// Gentle rate limit to avoid tripping upstream NiwaAI burst limits.
		select {
		case <-ctx.Done():
			return report, ctx.Err()
		case <-time.After(350 * time.Millisecond):
		}
	}
	return report, nil
}
