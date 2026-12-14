package controller

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

// XiaocongStudioConfig 是 Xiaocongseek 客户端的统一远端总控配置：
// 管理员在小葱 API 后台（系统设置 → 运营设置 → 客户端工作台总控）维护，
// 客户端通过 GET /api/client/studio-config（携带用户 sk- token）拉取并热更新。
const studioConfigOptionKey = "XiaocongStudioConfig"

const (
	studioConfigUploadMaxBytes  = 60 << 20 // 60 MB（支持图片、音频、短空镜视频、字体）
	studioConfigUploadKeyPrefix = "studio-config"
)

type StudioCoverStyleMeta struct {
	Badge         string   `json:"badge,omitempty"`
	Layout        string   `json:"layout,omitempty"`
	TitleColor    string   `json:"titleColor,omitempty"`
	AccentColor   string   `json:"accentColor,omitempty"`
	StrokeColor   string   `json:"strokeColor,omitempty"`
	BgGradient    []string `json:"bgGradient,omitempty"`
	BadgeBg       string   `json:"badgeBg,omitempty"`
	BadgeColor    string   `json:"badgeColor,omitempty"`
	SubtitleColor string   `json:"subtitleColor,omitempty"`
	Kind          string   `json:"kind,omitempty"`
	PromptHint    string   `json:"promptHint,omitempty"`
}

type StudioCoverStyleItem struct {
	ID                string                `json:"id"`
	Name              string                `json:"name"`
	Note              string                `json:"note,omitempty"`
	Tags              []string              `json:"tags,omitempty"`
	URL               string                `json:"url,omitempty"`
	ReferenceImageURL string                `json:"referenceImageUrl,omitempty"`
	SortWeight        int                   `json:"sortWeight,omitempty"`
	Disabled          bool                  `json:"disabled,omitempty"`
	Cover             *StudioCoverStyleMeta `json:"cover,omitempty"`
}

type StudioPublicAssetItem struct {
	ID       string   `json:"id"`
	Category string   `json:"category"`
	Name     string   `json:"name"`
	URL      string   `json:"url"`
	Ext      string   `json:"ext,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Note     string   `json:"note,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
}

type StudioPublicAssetsBlock struct {
	DisabledIDs []string                `json:"disabledIds"`
	Items       []StudioPublicAssetItem `json:"items"`
}

type StudioAiNodeModelsBlock struct {
	Routing          map[string]string `json:"routing"`
	LockUserOverride bool              `json:"lockUserOverride"`
}

type StudioStockMediaKeysBlock struct {
	PexelsApiKey     string `json:"pexelsApiKey"`
	PixabayApiKey    string `json:"pixabayApiKey"`
	LockUserOverride bool   `json:"lockUserOverride"`
}

type XiaocongStudioConfig struct {
	Version               string                    `json:"version"`
	UpdatedAt             int64                     `json:"updatedAt"`
	EditTemplates         []map[string]any          `json:"editTemplates"`
	DisabledTemplateIDs   []string                  `json:"disabledTemplateIds"`
	CoverStyles           []StudioCoverStyleItem    `json:"coverStyles"`
	DisabledCoverStyleIDs []string                  `json:"disabledCoverStyleIds"`
	PublicAssets          StudioPublicAssetsBlock   `json:"publicAssets"`
	AiNodeModels          StudioAiNodeModelsBlock   `json:"aiNodeModels"`
	StockMediaKeys        StudioStockMediaKeysBlock `json:"stockMediaKeys"`
}

func defaultStudioConfig() XiaocongStudioConfig {
	return XiaocongStudioConfig{
		Version:               "1",
		UpdatedAt:             0,
		EditTemplates:         []map[string]any{},
		DisabledTemplateIDs:   []string{},
		CoverStyles:           []StudioCoverStyleItem{},
		DisabledCoverStyleIDs: []string{},
		PublicAssets: StudioPublicAssetsBlock{
			DisabledIDs: []string{},
			Items:       []StudioPublicAssetItem{},
		},
		AiNodeModels: StudioAiNodeModelsBlock{
			Routing:          map[string]string{},
			LockUserOverride: false,
		},
		StockMediaKeys: StudioStockMediaKeysBlock{
			PexelsApiKey:     "",
			PixabayApiKey:    "",
			LockUserOverride: false,
		},
	}
}

func normalizeStudioConfig(in XiaocongStudioConfig) XiaocongStudioConfig {
	out := defaultStudioConfig()
	if strings.TrimSpace(in.Version) != "" {
		out.Version = strings.TrimSpace(in.Version)
	}
	out.UpdatedAt = in.UpdatedAt
	if in.EditTemplates != nil {
		out.EditTemplates = in.EditTemplates
	}
	if in.DisabledTemplateIDs != nil {
		out.DisabledTemplateIDs = cleanStringList(in.DisabledTemplateIDs)
	}
	if in.CoverStyles != nil {
		cleaned := make([]StudioCoverStyleItem, 0, len(in.CoverStyles))
		for i, item := range in.CoverStyles {
			id := strings.TrimSpace(item.ID)
			if id == "" {
				id = fmt.Sprintf("remote:cover-%d-%d", time.Now().Unix(), i)
			}
			item.ID = id
			item.Name = strings.TrimSpace(item.Name)
			if item.Name == "" {
				item.Name = fmt.Sprintf("云端封面风格 %d", i+1)
			}
			img := strings.TrimSpace(item.ReferenceImageURL)
			if img == "" {
				img = strings.TrimSpace(item.URL)
			}
			item.ReferenceImageURL = img
			item.URL = img
			item.Tags = cleanStringList(item.Tags)
			cleaned = append(cleaned, item)
		}
		out.CoverStyles = cleaned
	}
	if in.DisabledCoverStyleIDs != nil {
		out.DisabledCoverStyleIDs = cleanStringList(in.DisabledCoverStyleIDs)
	}
	out.PublicAssets.DisabledIDs = cleanStringList(in.PublicAssets.DisabledIDs)
	if in.PublicAssets.Items != nil {
		cleaned := make([]StudioPublicAssetItem, 0, len(in.PublicAssets.Items))
		for i, item := range in.PublicAssets.Items {
			u := strings.TrimSpace(item.URL)
			cat := strings.TrimSpace(item.Category)
			if u == "" || cat == "" {
				continue
			}
			if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
				continue
			}
			id := strings.TrimSpace(item.ID)
			if id == "" {
				id = fmt.Sprintf("asset-%d-%d", time.Now().Unix(), i)
			}
			name := strings.TrimSpace(item.Name)
			if name == "" {
				name = id
			}
			cleaned = append(cleaned, StudioPublicAssetItem{
				ID:       id,
				Category: cat,
				Name:     name,
				URL:      u,
				Ext:      strings.TrimSpace(item.Ext),
				Tags:     cleanStringList(item.Tags),
				Note:     strings.TrimSpace(item.Note),
				Disabled: item.Disabled,
			})
		}
		out.PublicAssets.Items = cleaned
	}
	out.AiNodeModels.LockUserOverride = in.AiNodeModels.LockUserOverride
	for k, v := range in.AiNodeModels.Routing {
		ck := strings.TrimSpace(k)
		cv := strings.TrimSpace(v)
		if ck != "" && cv != "" {
			out.AiNodeModels.Routing[ck] = cv
		}
	}
	out.StockMediaKeys = StudioStockMediaKeysBlock{
		PexelsApiKey:     strings.TrimSpace(in.StockMediaKeys.PexelsApiKey),
		PixabayApiKey:    strings.TrimSpace(in.StockMediaKeys.PixabayApiKey),
		LockUserOverride: in.StockMediaKeys.LockUserOverride,
	}
	return out
}

func cleanStringList(list []string) []string {
	seen := make(map[string]struct{}, len(list))
	out := make([]string, 0, len(list))
	for _, s := range list {
		v := strings.TrimSpace(s)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func readStudioConfig() (XiaocongStudioConfig, string) {
	common.OptionMapRWMutex.RLock()
	raw := strings.TrimSpace(common.OptionMap[studioConfigOptionKey])
	common.OptionMapRWMutex.RUnlock()
	if raw == "" {
		cfg := defaultStudioConfig()
		b, _ := json.Marshal(cfg)
		return cfg, string(b)
	}
	var parsed XiaocongStudioConfig
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		cfg := defaultStudioConfig()
		b, _ := json.Marshal(cfg)
		return cfg, string(b)
	}
	return normalizeStudioConfig(parsed), raw
}

// GetXiaocongStudioConfig 返回客户端工作台总控配置（管理端与桌面客户端共用，支持 ETag 304）。
func GetXiaocongStudioConfig(c *gin.Context) {
	cfg, raw := readStudioConfig()
	sum := sha256.Sum256([]byte(raw))
	etag := fmt.Sprintf(`"%s"`, hex.EncodeToString(sum[:8]))
	c.Header("ETag", etag)
	c.Header("Cache-Control", "no-cache")
	if strings.TrimSpace(c.GetHeader("If-None-Match")) == etag {
		c.Status(http.StatusNotModified)
		return
	}
	common.ApiSuccess(c, cfg)
}

// UpdateXiaocongStudioConfig 保存客户端工作台总控配置（仅超级管理员）。
func UpdateXiaocongStudioConfig(c *gin.Context) {
	var request XiaocongStudioConfig
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	next := normalizeStudioConfig(request)
	now := time.Now()
	next.UpdatedAt = now.UnixMilli()
	next.Version = now.Format("2006.01.02.150405")

	payload, err := json.Marshal(next)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.UpdateOption(studioConfigOptionKey, string(payload)); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, next)
}

// UploadXiaocongStudioAsset 上传封面参考图或公共素材文件（图片/音频/视频/字体）到七牛云，返回公网直链。
func UploadXiaocongStudioAsset(c *gin.Context) {
	config := system_setting.GetQiniuConfig()
	if !config.Configured() {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"success": false,
			"error":   "七牛云存储尚未配置，请先在「系统设置 → 运营设置 → 七牛云存储」完成配置",
		})
		return
	}
	contentType := strings.TrimSpace(strings.Split(c.GetHeader("Content-Type"), ";")[0])
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	filename := "asset"
	if raw := strings.TrimSpace(c.GetHeader("X-File-Name")); raw != "" {
		if decoded, err := url.QueryUnescape(raw); err == nil && strings.TrimSpace(decoded) != "" {
			filename = strings.TrimSpace(decoded)
		} else {
			filename = raw
		}
	}
	category := strings.TrimSpace(c.Query("category"))
	if category == "" {
		category = "misc"
	}
	prefix := fmt.Sprintf("%s/%s", studioConfigUploadKeyPrefix, category)

	data, err := io.ReadAll(io.LimitReader(c.Request.Body, studioConfigUploadMaxBytes+1))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if len(data) == 0 {
		common.ApiErrorMsg(c, "文件为空")
		return
	}
	if len(data) > studioConfigUploadMaxBytes {
		common.ApiErrorStatus(c, http.StatusRequestEntityTooLarge, common.NewMessage("单个素材文件不能超过 60 MB"))
		return
	}
	result, err := service.UploadToQiniuIn(c.Request.Context(), config, prefix, filename, contentType, data)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"url":  result.URL,
		"key":  result.Key,
		"name": filename,
		"size": result.Size,
	})
}
