package controller

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

const (
	xiaocongDigitalHumanChannel = "xiaocong-digital-human"
	xiaocongDigitalHumanTimeout = 15 * time.Second
	xiaocongDigitalHumanMaxBody = 4 << 20
	xiaocongDefaultPublicVoice  = "44"
)

func xiaocongResolveVoiceID(id string) string {
	switch strings.TrimSpace(id) {
	case "", "热心老板", "warm_boss":
		return xiaocongDefaultPublicVoice
	case "避坑提醒", "warn_friend":
		return "60"
	case "稳重师傅", "steady_pro":
		return "51"
	case "带看效果", "show_result":
		return "79"
	default:
		return strings.TrimSpace(id)
	}
}

func xiaocongIsPublicVoice(id string) bool {
	n, err := strconv.Atoi(strings.TrimSpace(id))
	if err != nil {
		return false
	}
	return n > 0 && n < 1000
}

func xiaocongTTSModelType(voiceID string, requested int) int {
	if requested == 1 || requested == 2 {
		return requested
	}
	if xiaocongIsPublicVoice(voiceID) {
		return 1
	}
	return 2
}

func niwaaiTrim(value any) string {
	text := strings.TrimSpace(fmt.Sprint(value))
	if text == "" || text == "<nil>" {
		return ""
	}
	return text
}

func niwaaiVoiceIDValue(id string) any {
	n, err := strconv.Atoi(strings.TrimSpace(id))
	if err == nil {
		return n
	}
	return id
}

// GetXiaocongDigitalHumanTTS synthesizes speech with the NiwaAI direct channel.
// Mixcut uses public emotional voices (model_type=1). Cloned voices stay model_type=2.
func GetXiaocongDigitalHumanTTS(c *gin.Context) {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var request struct {
		Text       string `json:"text"`
		VoiceID    string `json:"voice_id"`
		Language   string `json:"language"`
		ModelCode  string `json:"voice_model_code"`
		Instruction string `json:"instruction"`
		ModelType  int    `json:"model_type"`
	}
	if err = common.Unmarshal(raw, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	request.Text = strings.TrimSpace(request.Text)
	request.VoiceID = strings.TrimSpace(request.VoiceID)
	if request.Text == "" {
		common.ApiErrorMsg(c, "text is required")
		return
	}
	request.VoiceID = xiaocongResolveVoiceID(request.VoiceID)
	if strings.TrimSpace(request.Language) == "" {
		request.Language = "zh"
	}
	instruction := strings.TrimSpace(request.Instruction)
	if instruction == "" {
		instruction = "请用有情绪的口语说话，像店里的人在跟客人聊，不要播音腔。"
	}
	modelType := xiaocongTTSModelType(request.VoiceID, request.ModelType)
	var channel *model.Channel
	upstreamVoiceID := request.VoiceID
	passportID := ""
	if modelType == 2 && !xiaocongIsPublicVoice(request.VoiceID) {
		resolved, assetErr := service.ResolveXiaocongAssetForRequest(c.Request.Context(), c.GetInt("id"), model.XiaocongDHAssetTypeVoice, request.VoiceID)
		if assetErr != nil {
			respondXiaocongAssetError(c, assetErr)
			return
		}
		if resolved != nil {
			channel = resolved.Channel
			if resolved.UpstreamAssetID != "" {
				upstreamVoiceID = resolved.UpstreamAssetID
			}
			passportID = resolved.PassportID
		}
	}
	if channel == nil {
		channel, err = findXiaocongNiwaaiChannel()
		if err != nil {
			common.ApiError(c, err)
			return
		}
	}
	baseURL := ""
	if channel.BaseURL != nil {
		baseURL = strings.TrimRight(strings.TrimSpace(*channel.BaseURL), "/")
	}
	if baseURL == "" {
		common.ApiErrorMsg(c, "NiwaAI channel base URL is empty")
		return
	}
	appID, secret, err := splitXiaocongNiwaaiKey(channel.Key)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	path := ttsEndpointForVoice(request.ModelCode)
	if modelType == 1 && strings.TrimSpace(request.ModelCode) == "" {
		path = "/openapi/figure/audioMerge"
	}
	payload := map[string]any{
		"voice_id":               niwaaiVoiceIDValue(upstreamVoiceID),
		"model_type":             modelType,
		"text":                   request.Text,
		"content":                request.Text,
		"format":                 "WAV_16000HZ_MONO_16BIT",
		"volume":                 60,
		"speech_rate":            1,
		"pitch_rate":             1,
		"bit_rate":               32,
		"enable_word_timestamp":  false,
		"seed":                   0,
		"language_hints":         []string{request.Language},
		"instruction":            instruction,
		"enable_aigc_tag":        false,
		"aigc_propagator":        "",
		"aigc_propagate_id":      "",
		"hot_fix":                "",
		"enable_markdown_filter": false,
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 90*time.Second)
	defer cancel()
	response, err := callXiaocongNiwaai(ctx, baseURL, appID, secret, http.MethodPost, path, payload)
	if err != nil {
		if modelType == 2 && service.IsNiwaaiAssetNotFoundError(err) {
			if passportID != "" {
				_ = model.MarkXiaocongDHBindingFailed(passportID, channel.Id, err.Error())
				if asset, _ := model.GetXiaocongDHAssetByAssetID(passportID); asset != nil &&
					asset.SourceStatus == model.XiaocongDHSourceStatusReady && strings.TrimSpace(asset.SourceURL) != "" {
					_, _ = service.TriggerAsyncXiaocongAssetReclone(asset, channel)
					respondXiaocongAssetError(c, &service.XiaocongAssetError{
						HTTPStatus:    http.StatusConflict,
						Code:          service.XiaocongAssetErrRecloning,
						AssetID:       asset.AssetID,
						ChannelID:     channel.Id,
						RetryAfterSec: 15,
						Message:       "检测到该音色在当前上游账号不可用，已自动启动后台修复（不扣克隆费用），请稍候重试",
						ActionHint:    "poll_and_retry",
					})
					return
				}
			}
			respondXiaocongAssetError(c, &service.XiaocongAssetError{
				HTTPStatus: http.StatusConflict,
				Code:       service.XiaocongAssetErrLegacyNoSource,
				AssetID:    passportID,
				Message:    "当前克隆音色已失效且未留存源素材，请重新上传音频克隆（表单内容已保留）",
				ActionHint: "reclone_upload",
			})
			return
		}
		common.ApiError(c, err)
		return
	}
	data, _ := response["data"].(map[string]any)
	if data == nil {
		common.ApiErrorMsg(c, "NiwaAI TTS returned no data")
		return
	}
	data, err = waitNiwaaiAudio(ctx, baseURL, appID, secret, data)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	audioURL := niwaaiTrim(data["audio_url"])
	if audioURL == "" {
		common.ApiErrorMsg(c, "NiwaAI TTS returned no audio_url")
		return
	}
	common.ApiSuccess(c, gin.H{
		"audio_url":      audioURL,
		"audio_id":       data["audio_id"],
		"audio_duration": data["audio_duration"],
		"merge_status":   data["merge_status"],
		"voice_id":       request.VoiceID,
		"model_type":     modelType,
	})
}

func waitNiwaaiAudio(ctx context.Context, baseURL, appID, secret string, data map[string]any) (map[string]any, error) {
	if niwaaiTrim(data["audio_url"]) != "" {
		return data, nil
	}
	audioID := niwaaiTrim(data["audio_id"])
	if audioID == "" {
		return nil, fmt.Errorf("NiwaAI TTS returned no audio id")
	}
	ticker := time.NewTicker(800 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("配音超时")
		case <-ticker.C:
			envelope, err := callXiaocongNiwaai(ctx, baseURL, appID, secret, http.MethodGet, "/openapi/figure/audioMergeStatus/"+audioID, nil)
			if err != nil {
				return nil, err
			}
			item, _ := envelope["data"].(map[string]any)
			if item == nil {
				continue
			}
			status := niwaaiTrim(item["merge_status"])
			if niwaaiTrim(item["audio_url"]) != "" || status == "2" {
				return item, nil
			}
			if status == "3" {
				return nil, fmt.Errorf("配音失败")
			}
		}
	}
}

// GetXiaocongDigitalHumanVoices lists NiwaAI public voices for mixcut narration.
func GetXiaocongDigitalHumanVoices(c *gin.Context) {
	channel, err := findXiaocongNiwaaiChannel()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	baseURL := ""
	if channel.BaseURL != nil {
		baseURL = strings.TrimRight(strings.TrimSpace(*channel.BaseURL), "/")
	}
	if baseURL == "" {
		common.ApiErrorMsg(c, "NiwaAI channel base URL is empty")
		return
	}
	appID, secret, err := splitXiaocongNiwaaiKey(channel.Key)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	envelope, err := callXiaocongNiwaai(c.Request.Context(), baseURL, appID, secret, http.MethodGet, "/openapi/figure/publicVoiceList", nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	voices := make([]map[string]any, 0)
	for _, row := range niwaaiListItems(envelope["data"]) {
		id := niwaaiTrim(row["voice_id"])
		name := niwaaiTrim(row["voice_name"])
		if id == "" {
			continue
		}
		if name == "" {
			name = id
		}
		voices = append(voices, map[string]any{
			"voice_id": id,
			"name":     name,
			"sex":      row["sex"],
			"public":   true,
		})
	}
	common.ApiSuccess(c, gin.H{"voices": voices})
}

// GetXiaocongDigitalHumanAvatars lists cloned avatars from the bound NiwaAI
// channel, including the original sample video so the studio can show a cover.
func GetXiaocongDigitalHumanAvatars(c *gin.Context) {
	channel, err := findXiaocongNiwaaiChannel()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	baseURL := ""
	if channel.BaseURL != nil {
		baseURL = strings.TrimRight(strings.TrimSpace(*channel.BaseURL), "/")
	}
	if baseURL == "" {
		common.ApiErrorMsg(c, "NiwaAI channel base URL is empty")
		return
	}
	appID, secret, err := splitXiaocongNiwaaiKey(channel.Key)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	envelope, err := callXiaocongNiwaai(c.Request.Context(), baseURL, appID, secret, http.MethodGet, "/openapi/video/list", nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	want := strings.TrimSpace(c.Query("id"))
	avatars := make([]map[string]any, 0)
	for _, row := range niwaaiListItems(envelope["data"]) {
		avatar := xiaocongAvatarFromNiwaai(row)
		if avatar == nil {
			continue
		}
		id := fmt.Sprint(avatar["model_id"])
		if want != "" && id != want {
			continue
		}
		avatars = append(avatars, avatar)
	}
	common.ApiSuccess(c, gin.H{"avatars": avatars})
}

func niwaaiListItems(data any) []map[string]any {
	switch typed := data.(type) {
	case []any:
		items := make([]map[string]any, 0, len(typed))
		for _, row := range typed {
			item, ok := row.(map[string]any)
			if ok {
				items = append(items, item)
			}
		}
		return items
	case map[string]any:
		for _, key := range []string{"list", "records", "rows", "items"} {
			if nested, ok := typed[key]; ok {
				return niwaaiListItems(nested)
			}
		}
	}
	return nil
}

func xiaocongPlatformCode(item map[string]any) string {
	name := strings.TrimSpace(fmt.Sprint(item["platform_name"]))
	code := strings.TrimSpace(fmt.Sprint(item["platform_code"]))
	upper := strings.ToUpper(name + " " + code)
	switch {
	case strings.Contains(upper, "XPRO"):
		return "XPro"
	case strings.Contains(upper, "NWMAX"):
		return "NWMax"
	case strings.Contains(upper, "VPRO"):
		return "VPro"
	case strings.Contains(upper, "MAX"):
		return "Max"
	case strings.Contains(upper, "PRO"):
		return "Pro"
	}
	if code != "" && code != "<nil>" {
		return code
	}
	return ""
}

func xiaocongAvatarFromNiwaai(item map[string]any) map[string]any {
	if item == nil {
		return nil
	}
	id := strings.TrimSpace(fmt.Sprint(item["id"]))
	if id == "" || id == "<nil>" {
		return nil
	}
	name := strings.TrimSpace(fmt.Sprint(item["name"]))
	if name == "" || name == "<nil>" {
		name = id
	}
	sample := strings.TrimSpace(fmt.Sprint(item["video_oss_url"]))
	if sample == "<nil>" {
		sample = ""
	}
	cover := strings.TrimSpace(fmt.Sprint(item["video_cover"]))
	if cover == "<nil>" {
		cover = ""
	}
	return map[string]any{
		"model_id":   id,
		"name":       name,
		"model_code": xiaocongPlatformCode(item),
		"sample_url": sample,
		"cover_url":  cover,
	}
}

func findXiaocongNiwaaiChannel() (*model.Channel, error) {
	channels, err := model.GetChannelsByType(0, 200, true, constant.ChannelTypeTaskPlugin)
	if err != nil {
		return nil, fmt.Errorf("list task plugin channels: %w", err)
	}
	for _, channel := range channels {
		if channel.Status != 1 || strings.TrimSpace(channel.GetSetting().TaskPluginKey) != xiaocongDigitalHumanChannel {
			continue
		}
		full, lookupErr := model.GetChannelById(channel.Id, true)
		if lookupErr != nil {
			return nil, fmt.Errorf("read digital human channel: %w", lookupErr)
		}
		if strings.HasPrefix(strings.TrimSpace(full.Key), "niwaai|") {
			return full, nil
		}
	}
	return nil, fmt.Errorf("no enabled %s NiwaAI channel", xiaocongDigitalHumanChannel)
}

func splitXiaocongNiwaaiKey(key string) (string, string, error) {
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

func ttsEndpointForVoice(modelCode string) string {
	switch strings.ToUpper(strings.TrimSpace(modelCode)) {
	case "PRO":
		return "/openapi/figure/audioMerge"
	case "MAX":
		return "/openapi/figure/maxAudioMerge"
	case "NWMAX":
		return "/openapi/figure/NWMaxMerge"
	default:
		return "/openapi/figure/proVoiceMerge"
	}
}

func callXiaocongNiwaai(ctx context.Context, baseURL, appID, secret, method, path string, payload map[string]any) (map[string]any, error) {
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
	request, err := http.NewRequestWithContext(ctx, method, baseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("build NiwaAI request: %w", err)
	}
	request.Header.Set("appId", appID)
	request.Header.Set("timestamp", strconv.FormatInt(timestamp, 10))
	request.Header.Set("sign", sign)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: xiaocongDigitalHumanTimeout}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("NiwaAI request failed: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, xiaocongDigitalHumanMaxBody))
	if err != nil {
		return nil, fmt.Errorf("read NiwaAI response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("NiwaAI request failed (HTTP %d)", response.StatusCode)
	}
	var envelope map[string]any
	if err = common.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("decode NiwaAI response: %w", err)
	}
	code := fmt.Sprint(envelope["code"])
	if code != "1" && code != "200" {
		message := strings.TrimSpace(fmt.Sprint(envelope["msg"]))
		if message == "" || message == "<nil>" {
			message = "NiwaAI request failed"
		}
		return nil, fmt.Errorf("%s", message)
	}
	return envelope, nil
}


