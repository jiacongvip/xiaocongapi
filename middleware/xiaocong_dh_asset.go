package middleware

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

const ContextKeyXiaocongCloneMeta = "xiaocong_dh_clone_meta"

// XiaocongCloneRequestMeta captures clone source details before submission so
// the post-submit hook can mint a permanent dh_assets passport and binding.
type XiaocongCloneRequestMeta struct {
	UserID       int
	AssetType    string
	Name         string
	ModelCode    string
	SourceURL    string
	SourceSHA256 string
	CloneParams  service.XiaocongCloneParams
}

func isPublicVoiceRef(id string) bool {
	s := strings.TrimSpace(id)
	switch s {
	case "", "热心老板", "warm_boss", "避坑提醒", "warn_friend", "稳重师傅", "steady_pro", "带看效果", "show_result":
		return true
	}
	n, err := strconv.Atoi(s)
	return err == nil && n > 0 && n < 1000
}

// PrepareXiaocongDHAssetPassport intercepts /v1/tasks/xiaocong-digital-human
// before channel distribution and billing:
//  1. For xdh-audio / xdh-avatar-video: resolves internal ast_* passport IDs
//     (and known legacy upstream IDs), pins the channel where that asset is
//     ready (affinity routing), and rewrites the request body to the bound
//     upstream ID. If async re-cloning is needed or source material is missing,
//     returns a structured error BEFORE any quota pre-consume.
//  2. For xdh-voice-clone / xdh-avatar-clone: archives sample_url into our own
//     Qiniu OSS bucket and stashes clone metadata on context for post-submit
//     passport minting.
func PrepareXiaocongDHAssetPassport() gin.HandlerFunc {
	return func(c *gin.Context) {
		if strings.TrimSpace(c.Param("key")) != service.XiaocongDigitalHumanPluginKey {
			c.Next()
			return
		}
		if c.Request.Body == nil {
			c.Next()
			return
		}
		raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 4<<20))
		if err != nil || len(raw) == 0 {
			c.Request.Body = io.NopCloser(bytes.NewReader(raw))
			c.Next()
			return
		}
		var body map[string]any
		if unmarshalErr := common.Unmarshal(raw, &body); unmarshalErr != nil || body == nil {
			c.Request.Body = io.NopCloser(bytes.NewReader(raw))
			c.Next()
			return
		}

		modelName := strings.TrimSpace(stringField(body, "model"))
		userID := c.GetInt("id")
		modified := false

		switch modelName {
		case "xdh-voice-clone", "xdh-avatar-clone":
			assetType := model.XiaocongDHAssetTypeVoice
			if modelName == "xdh-avatar-clone" {
				assetType = model.XiaocongDHAssetTypeAvatar
			}
			sampleURL := firstNonEmpty(
				stringField(body, "sample_url"),
				stringField(body, "url"),
				stringField(body, "audio_url"),
				stringField(body, "video_url"),
			)
			name := firstNonEmpty(stringField(body, "name"), stringField(body, "title"))
			modelCode := firstNonEmpty(
				stringField(body, "model_code"),
				stringField(body, "avatar_platform_code"),
				stringField(body, "platform_code"),
			)
			sex := 1
			if rawSex, ok := body["sex"]; ok {
				if parsed, err := strconv.Atoi(strings.TrimSpace(stringValue(rawSex))); err == nil && parsed == 2 {
					sex = 2
				}
			}
			archivedURL, shaHex, archived := service.EnsureXiaocongSourceInOwnOSS(c.Request.Context(), sampleURL, name)
			if archived && archivedURL != "" && archivedURL != sampleURL {
				body["sample_url"] = archivedURL
				modified = true
			}
			c.Set(ContextKeyXiaocongCloneMeta, &XiaocongCloneRequestMeta{
				UserID:       userID,
				AssetType:    assetType,
				Name:         name,
				ModelCode:    modelCode,
				SourceURL:    archivedURL,
				SourceSHA256: shaHex,
				CloneParams: service.XiaocongCloneParams{
					Sex:          sex,
					Language:     stringField(body, "language"),
					Description:  firstNonEmpty(stringField(body, "description"), stringField(body, "instruction")),
					Text:         firstNonEmpty(stringField(body, "text"), stringField(body, "content")),
					MinimaxModel: stringField(body, "minimax_model"),
				},
			})

		case "xdh-audio":
			voiceRef := firstNonEmpty(
				stringField(body, "selected_voice_id"),
				stringField(body, "voice_id"),
				stringField(body, "resolved_voice_id"),
			)
			if voiceRef != "" && !isPublicVoiceRef(voiceRef) {
				resolved, assetErr := service.ResolveXiaocongAssetForRequest(c.Request.Context(), userID, model.XiaocongDHAssetTypeVoice, voiceRef)
				if assetErr != nil {
					abortXiaocongAssetError(c, assetErr)
					return
				}
				if resolved != nil && resolved.Channel != nil {
					pinXiaocongAssetChannel(c, resolved.Channel.Id)
					if resolved.UpstreamAssetID != "" && resolved.UpstreamAssetID != voiceRef {
						body["selected_voice_id"] = resolved.UpstreamAssetID
						body["voice_id"] = resolved.UpstreamAssetID
						modified = true
					}
				}
			}

		case "xdh-avatar-video":
			avatarRef := firstNonEmpty(
				stringField(body, "avatar_model_id"),
				stringField(body, "selected_avatar_model_id"),
				stringField(body, "model_id"),
			)
			platformCode := strings.ToUpper(firstNonEmpty(
				stringField(body, "avatar_platform_code"),
				stringField(body, "platform_code"),
				stringField(body, "model_code"),
			))
			if avatarRef != "" && !strings.Contains(platformCode, "XPRO") {
				resolved, assetErr := service.ResolveXiaocongAssetForRequest(c.Request.Context(), userID, model.XiaocongDHAssetTypeAvatar, avatarRef)
				if assetErr != nil {
					abortXiaocongAssetError(c, assetErr)
					return
				}
				if resolved != nil && resolved.Channel != nil {
					pinXiaocongAssetChannel(c, resolved.Channel.Id)
					if resolved.UpstreamAssetID != "" && resolved.UpstreamAssetID != avatarRef {
						body["selected_avatar_model_id"] = resolved.UpstreamAssetID
						body["avatar_model_id"] = resolved.UpstreamAssetID
						body["model_id"] = resolved.UpstreamAssetID
						modified = true
					}
				}
			}
		}

		if modified {
			if rewritten, marshalErr := common.Marshal(body); marshalErr == nil {
				raw = rewritten
			}
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(raw))
		c.Request.ContentLength = int64(len(raw))
		c.Next()
	}
}

func pinXiaocongAssetChannel(c *gin.Context, channelID int) {
	if channelID <= 0 {
		return
	}
	service.GetChannelConstraints(c).AddPin(dto.ChannelPin{
		ChannelId: channelID,
		Source:    dto.PinSourceOriginTask,
		Rank:      dto.PinRankOriginTask,
		RetryMode: dto.PinRetrySameChannel,
	})
}

func abortXiaocongAssetError(c *gin.Context, assetErr *service.XiaocongAssetError) {
	status := assetErr.HTTPStatus
	if status == 0 {
		status = http.StatusConflict
	}
	c.AbortWithStatusJSON(status, gin.H{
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

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return strings.TrimSpace(stringValue(v))
}

func stringValue(v any) string {
	switch typed := v.(type) {
	case string:
		return typed
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	default:
		return ""
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
