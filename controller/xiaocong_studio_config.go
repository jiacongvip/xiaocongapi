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

	// 清单状态：未配置 / 有效清单 / 主动清空。客户端只认 active/cleared + manifestComplete=true 才允许清理本地缓存。
	studioManifestStateUnconfigured = "unconfigured"
	studioManifestStateActive       = "active"
	studioManifestStateCleared      = "cleared"
	studioManifestStateLegacy       = "legacy"

	studioConfigSchemaVersion = 2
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
	// ContentVersion 单项内容版本：同名素材内容更新后必须变化，客户端据此判断是否需要重新下载
	ContentVersion string `json:"contentVersion,omitempty"`
	UpdatedAt      int64  `json:"updatedAt,omitempty"`
}

type StudioPublicAssetsBlock struct {
	DisabledIDs []string                `json:"disabledIds"`
	Items       []StudioPublicAssetItem `json:"items"`
	// ManifestComplete/State/Scope/Total/Revision：清单有效性与完整范围（C2）
	// 旧配置（历史数据）这些字段为空 → 客户端按旧网关处理：只新增/更新，不清理本地缓存
	ManifestComplete bool   `json:"manifestComplete"`
	ManifestState    string `json:"manifestState,omitempty"`
	ManifestScope    string `json:"manifestScope,omitempty"`
	ManifestTotal    int    `json:"manifestTotal,omitempty"`
	ManifestRevision string `json:"manifestRevision,omitempty"`
	ClearedAt        int64  `json:"clearedAt,omitempty"`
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
	Revision              int64                     `json:"revision,omitempty"`
	SchemaVersion         int                       `json:"schemaVersion,omitempty"`
	UpdatedAt             int64                     `json:"updatedAt"`
	EditTemplates         []map[string]any          `json:"editTemplates"`
	DisabledTemplateIDs   []string                  `json:"disabledTemplateIds"`
	CoverStyles           []StudioCoverStyleItem    `json:"coverStyles"`
	DisabledCoverStyleIDs []string                  `json:"disabledCoverStyleIds"`
	PublicAssets          StudioPublicAssetsBlock   `json:"publicAssets"`
	AiNodeModels          StudioAiNodeModelsBlock   `json:"aiNodeModels"`
	StockMediaKeys        StudioStockMediaKeysBlock `json:"stockMediaKeys"`
}

// updateStudioConfigRequest 保存请求：兼容直接 PUT 裸配置（老管理端），同时支持条件写字段。
type updateStudioConfigRequest struct {
	XiaocongStudioConfig
	// ExpectedVersion / ExpectedRevision 为读取配置时拿到的基线版本；缺省（老管理端/过期页面）时拒绝覆盖已配置数据
	ExpectedVersion  string `json:"expectedVersion,omitempty"`
	ExpectedRevision *int64 `json:"expectedRevision,omitempty"`
	// ClearPublicAssets / ConfirmClearPublicAssets：清空公共素材库必须同时显式声明意图并确认，且基线版本匹配；
	// 只提交 items=[] 不会被当作清空（会保留原清单，若原清单非空则拒绝）。
	ClearPublicAssets        bool `json:"clearPublicAssets,omitempty"`
	ConfirmClearPublicAssets bool `json:"confirmClearPublicAssets,omitempty"`
}

type studioConfigReadState int

const (
	studioConfigStateUnconfigured studioConfigReadState = iota
	studioConfigStateConfigured
	studioConfigStateError
)

func defaultStudioConfig() XiaocongStudioConfig {
	return XiaocongStudioConfig{
		Version:               "1",
		Revision:              0,
		SchemaVersion:         studioConfigSchemaVersion,
		UpdatedAt:             0,
		EditTemplates:         []map[string]any{},
		DisabledTemplateIDs:   []string{},
		CoverStyles:           []StudioCoverStyleItem{},
		DisabledCoverStyleIDs: []string{},
		PublicAssets: StudioPublicAssetsBlock{
			DisabledIDs:      []string{},
			Items:            []StudioPublicAssetItem{},
			ManifestComplete: false,
			ManifestState:    studioManifestStateUnconfigured,
			ManifestScope:    "full",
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
	if in.Revision > 0 {
		out.Revision = in.Revision
	}
	if in.SchemaVersion > 0 {
		out.SchemaVersion = in.SchemaVersion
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
				ID:             id,
				Category:       cat,
				Name:           name,
				URL:            u,
				Ext:            strings.TrimSpace(item.Ext),
				Tags:           cleanStringList(item.Tags),
				Note:           strings.TrimSpace(item.Note),
				Disabled:       item.Disabled,
				ContentVersion: strings.TrimSpace(item.ContentVersion),
				UpdatedAt:      item.UpdatedAt,
			})
		}
		out.PublicAssets.Items = cleaned
	}
	// 保留清单完整性/状态字段（GET 读取历史配置时原样反映；保存时由 UpdateXiaocongStudioConfig 重新裁定）
	out.PublicAssets.ManifestComplete = in.PublicAssets.ManifestComplete
	out.PublicAssets.ManifestState = strings.TrimSpace(in.PublicAssets.ManifestState)
	out.PublicAssets.ManifestScope = strings.TrimSpace(in.PublicAssets.ManifestScope)
	out.PublicAssets.ManifestTotal = in.PublicAssets.ManifestTotal
	out.PublicAssets.ManifestRevision = strings.TrimSpace(in.PublicAssets.ManifestRevision)
	out.PublicAssets.ClearedAt = in.PublicAssets.ClearedAt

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

// studioAssetContentFingerprint 当调用方未显式提供 contentVersion 时，用 URL + 扩展名生成稳定的内容指纹
func studioAssetContentFingerprint(rawURL string, ext string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawURL) + "|" + strings.ToLower(strings.TrimSpace(ext))))
	return "cv-" + hex.EncodeToString(sum[:8])
}

// assignStudioAssetContentVersions 为素材补齐内容版本：
//   - 调用方已提供（例如同名覆盖上传时显式刷新）→ 原样保留；
//   - 旧配置里同 ID 且 URL/扩展名没变 → 沿用旧 contentVersion，避免客户端误判需要重新下载；
//   - 新条目或 URL/扩展名变化（同名替换）→ 重新生成，客户端会重新拉取并区分新旧版本。
func assignStudioAssetContentVersions(next *XiaocongStudioConfig, prev *XiaocongStudioConfig, nowMs int64, prevUnconfigured bool) {
	prevById := make(map[string]StudioPublicAssetItem)
	if !prevUnconfigured && prev != nil {
		for _, item := range prev.PublicAssets.Items {
			if item.ID != "" {
				prevById[item.ID] = item
			}
		}
	}
	for i := range next.PublicAssets.Items {
		item := &next.PublicAssets.Items[i]
		old, hasOld := prevById[item.ID]
		if item.ContentVersion == "" {
			if hasOld && old.ContentVersion != "" && old.URL == item.URL && strings.EqualFold(old.Ext, item.Ext) {
				item.ContentVersion = old.ContentVersion
			} else {
				item.ContentVersion = studioAssetContentFingerprint(item.URL, item.Ext)
			}
		}
		if item.UpdatedAt <= 0 {
			if hasOld && old.UpdatedAt > 0 && old.URL == item.URL && strings.EqualFold(old.Ext, item.Ext) {
				item.UpdatedAt = old.UpdatedAt
			} else {
				item.UpdatedAt = nowMs
			}
		}
	}
}

// readStudioConfigDetailed 读取配置并区分三种状态：
//   - unconfigured：从未保存过配置（返回默认展示配置，但绝不授权客户端清理）
//   - configured：正常解析
//   - error：配置原始值存在但 JSON 损坏（读取失败），调用方必须报错而不是回退默认空配置
func readStudioConfigDetailed() (XiaocongStudioConfig, string, studioConfigReadState, error) {
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[studioConfigOptionKey]
	common.OptionMapRWMutex.RUnlock()
	if strings.TrimSpace(raw) == "" {
		return defaultStudioConfig(), "", studioConfigStateUnconfigured, nil
	}
	var parsed XiaocongStudioConfig
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return XiaocongStudioConfig{}, raw, studioConfigStateError, err
	}
	return normalizeStudioConfig(parsed), raw, studioConfigStateConfigured, nil
}

func readStudioConfig() (XiaocongStudioConfig, string) {
	cfg, raw, state, _ := readStudioConfigDetailed()
	if state == studioConfigStateConfigured {
		return cfg, raw
	}
	fallback := defaultStudioConfig()
	if state == studioConfigStateError {
		fallback = defaultStudioConfig()
		fallback.PublicAssets.Items = nil
		fallback.PublicAssets.DisabledIDs = nil
		fallback.PublicAssets.ManifestComplete = false
		fallback.PublicAssets.ManifestState = studioManifestStateUnconfigured
	}
	b, _ := json.Marshal(fallback)
	return fallback, string(b)
}

// GetXiaocongStudioConfig 返回客户端工作台总控配置（管理端与桌面客户端共用，支持 ETag 304）。
func GetXiaocongStudioConfig(c *gin.Context) {
	cfg, raw, state, err := readStudioConfigDetailed()
	if state == studioConfigStateError {
		// 读取失败绝不回退默认空配置（那会让客户端误以为素材被清空）
		common.SysError(fmt.Sprintf("read xiaocong studio config failed: %v", err))
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("studio config read failed: invalid stored json"))
		return
	}
	if state == studioConfigStateUnconfigured {
		// 未配置：items / disabledIds 输出 null（老客户端 Array.isArray(null)=false 也不会触发清理），状态明确标 unconfigured
		cfg = defaultStudioConfig()
		cfg.PublicAssets.DisabledIDs = nil
		cfg.PublicAssets.Items = nil
		cfg.PublicAssets.ManifestComplete = false
		cfg.PublicAssets.ManifestState = studioManifestStateUnconfigured
		cfg.PublicAssets.ManifestScope = "full"
		b, _ := json.Marshal(cfg)
		raw = string(b)
	} else if cfg.PublicAssets.ManifestState == "" {
		// 历史已保存配置（无清单证明字段）：回传 legacy，新客户端只新增/更新不清理，等后台重新保存后升级
		cfg.PublicAssets.ManifestState = studioManifestStateLegacy
	}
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

var studioPublicAssetCategories = map[string]struct{}{
	"music": {}, "sfx": {}, "emotions": {}, "voices": {}, "stickers": {}, "broll": {},
	"fonts": {}, "intro_outro": {}, "restyle_bg": {}, "restyle_outfit": {}, "covers": {},
}

func studioRawJSONPresent(raw json.RawMessage) bool {
	t := strings.TrimSpace(string(raw))
	return t != "" && t != "null"
}

// validateStudioPublicAssetItems 严格校验后台提交的完整素材清单：
// 任一条目残缺、分类非法、URL 非法、ID/同分类名称重复都整批拒绝，绝不静默过滤后发布为完整清单。
func validateStudioPublicAssetItems(items []StudioPublicAssetItem) ([]StudioPublicAssetItem, string) {
	out := make([]StudioPublicAssetItem, 0, len(items))
	seenIDs := make(map[string]int, len(items))
	seenNames := make(map[string]int, len(items))
	for i, item := range items {
		row := i + 1
		id := strings.TrimSpace(item.ID)
		if id == "" {
			return nil, fmt.Sprintf("第 %d 条公共素材缺少 id（已整批拒绝，未保存任何修改）", row)
		}
		if id == "." || id == ".." || strings.ContainsAny(id, "/\\") {
			return nil, fmt.Sprintf("第 %d 条公共素材 id 非法：%s（已整批拒绝）", row, id)
		}
		if prev, ok := seenIDs[id]; ok {
			return nil, fmt.Sprintf("第 %d 条与第 %d 条公共素材 id 重复：%s（已整批拒绝）", row, prev+1, id)
		}
		seenIDs[id] = i

		category := strings.TrimSpace(item.Category)
		if category == "" {
			return nil, fmt.Sprintf("第 %d 条公共素材缺少 category（已整批拒绝）", row)
		}
		if _, ok := studioPublicAssetCategories[category]; !ok {
			return nil, fmt.Sprintf("第 %d 条公共素材分类无效：%s（已整批拒绝）", row, category)
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			return nil, fmt.Sprintf("第 %d 条公共素材缺少 name（已整批拒绝）", row)
		}
		nameKey := category + "\x00" + name
		if prev, ok := seenNames[nameKey]; ok {
			return nil, fmt.Sprintf("第 %d 条与第 %d 条公共素材同分类下名称重复：%s / %s（已整批拒绝）", row, prev+1, category, name)
		}
		seenNames[nameKey] = i

		u := strings.TrimSpace(item.URL)
		if u == "" {
			return nil, fmt.Sprintf("第 %d 条公共素材缺少 url（已整批拒绝）", row)
		}
		if strings.ContainsAny(u, " \t\r\n") {
			return nil, fmt.Sprintf("第 %d 条公共素材 url 含有空白字符（已整批拒绝）", row)
		}
		parsed, err := url.Parse(u)
		if err != nil || parsed == nil || (!strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https")) || strings.TrimSpace(parsed.Host) == "" {
			return nil, fmt.Sprintf("第 %d 条公共素材 url 必须是有效的 http(s) 直链（已整批拒绝）", row)
		}
		out = append(out, StudioPublicAssetItem{
			ID:             id,
			Category:       category,
			Name:           name,
			URL:            u,
			Ext:            strings.TrimSpace(item.Ext),
			Tags:           cleanStringList(item.Tags),
			Note:           strings.TrimSpace(item.Note),
			Disabled:       item.Disabled,
			ContentVersion: strings.TrimSpace(item.ContentVersion),
			UpdatedAt:      item.UpdatedAt,
		})
	}
	return out, ""
}

// UpdateXiaocongStudioConfig 保存客户端工作台总控配置（仅超级管理员）。
// 条件写：必须携带读取时拿到的 expectedVersion / expectedRevision，数据库层再用读取时的原始 JSON 做 CAS，
// 防止多名管理员并发编辑时后保存者静默覆盖前者。
func UpdateXiaocongStudioConfig(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal(body, &rawFields); err != nil || rawFields == nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	var request updateStudioConfigRequest
	if err := common.Unmarshal(body, &request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}

	// 探测 publicAssets / items / disabledIds 是否真实提交：缺 publicAssets 或 items 时保留原清单及版本语义
	itemsPresent := false
	disabledIdsPresent := false
	if rawPA, ok := rawFields["publicAssets"]; ok && studioRawJSONPresent(rawPA) {
		var paFields map[string]json.RawMessage
		if err := json.Unmarshal(rawPA, &paFields); err != nil || paFields == nil {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("publicAssets 必须是对象"))
			return
		}
		if rawItems, ok := paFields["items"]; ok && studioRawJSONPresent(rawItems) {
			var rawItemsList []json.RawMessage
			if err := json.Unmarshal(rawItems, &rawItemsList); err != nil {
				common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("publicAssets.items 必须是数组"))
				return
			}
			itemsPresent = true
		}
		if rawDisabled, ok := paFields["disabledIds"]; ok && studioRawJSONPresent(rawDisabled) {
			var rawDisabledList []string
			if err := json.Unmarshal(rawDisabled, &rawDisabledList); err != nil {
				common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("publicAssets.disabledIds 必须是字符串数组"))
				return
			}
			disabledIdsPresent = true
		}
	}

	prev, raw, state, err := readStudioConfigDetailed()
	if state == studioConfigStateError {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("stored studio config is unreadable; refusing to overwrite"))
		return
	}

	expectedVersion := strings.TrimSpace(request.ExpectedVersion)
	hasBaseline := expectedVersion != "" || request.ExpectedRevision != nil
	if state == studioConfigStateConfigured {
		// 老管理端/过期页面未携带基线版本：不允许静默覆盖已有素材配置
		if !hasBaseline {
			common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("missing expectedVersion: please refresh studio config and retry"))
			return
		}
		if expectedVersion != "" && expectedVersion != prev.Version {
			common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("studio config version conflict: please refresh and merge"))
			return
		}
		if request.ExpectedRevision != nil && *request.ExpectedRevision != prev.Revision {
			common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("studio config revision conflict: please refresh and merge"))
			return
		}
	} else if hasBaseline {
		if expectedVersion != "" && expectedVersion != prev.Version {
			common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("studio config version conflict: please refresh and merge"))
			return
		}
		if request.ExpectedRevision != nil && *request.ExpectedRevision != prev.Revision {
			common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("studio config revision conflict: please refresh and merge"))
			return
		}
	}

	// 保存前先严格分类 publicAssets：缺字段 / 有效非空清单 / 缺省保留 / 用户确认清空；非法清单一律整批拒绝
	manifestMode := "" // ""=保留原清单语义；active=有效非空清单；cleared=明确确认清空
	validatedItems := []StudioPublicAssetItem{}
	preservePublicBlock := false
	if itemsPresent {
		items, reason := validateStudioPublicAssetItems(request.PublicAssets.Items)
		if reason != "" {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage(reason))
			return
		}
		validatedItems = items
		if len(items) > 0 {
			if request.ClearPublicAssets || request.ConfirmClearPublicAssets {
				common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("clearPublicAssets/confirmClearPublicAssets 不能与未清空的 items 同时提交"))
				return
			}
			manifestMode = "active"
		} else if request.ClearPublicAssets || request.ConfirmClearPublicAssets {
			if !request.ClearPublicAssets || !request.ConfirmClearPublicAssets {
				common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("清空公共素材库必须同时提交 clearPublicAssets=true 与 confirmClearPublicAssets=true"))
				return
			}
			if !hasBaseline {
				common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("清空公共素材库必须携带匹配的 expectedVersion / expectedRevision 基线"))
				return
			}
			manifestMode = "cleared"
		} else {
			prevHasPublishedList := len(prev.PublicAssets.Items) > 0 ||
				(state == studioConfigStateConfigured && prev.PublicAssets.ManifestState == studioManifestStateActive)
			if prevHasPublishedList {
				common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("publicAssets.items 不能直接提交空数组来清空已有素材：如确认清空，请提交 clearPublicAssets=true 且 confirmClearPublicAssets=true 并基于最新基线"))
				return
			}
			// 原先未配置或已清空：没有非空→清空的变化，保留原清单状态/版本语义，不放大为新的 cleared
			preservePublicBlock = true
		}
	} else {
		if request.ClearPublicAssets || request.ConfirmClearPublicAssets {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("清空公共素材库必须显式提交 publicAssets.items=[] 并同时提交 clearPublicAssets=true、confirmClearPublicAssets=true"))
			return
		}
		// 缺 publicAssets 或 items：保留原清单与 manifest 版本语义
		preservePublicBlock = true
	}

	next := normalizeStudioConfig(request.XiaocongStudioConfig)
	if preservePublicBlock {
		next.PublicAssets = prev.PublicAssets
		if next.PublicAssets.Items == nil {
			next.PublicAssets.Items = []StudioPublicAssetItem{}
		}
		if next.PublicAssets.DisabledIDs == nil {
			next.PublicAssets.DisabledIDs = []string{}
		}
	} else if manifestMode == "active" {
		next.PublicAssets.Items = validatedItems
		if !disabledIdsPresent && state == studioConfigStateConfigured {
			next.PublicAssets.DisabledIDs = prev.PublicAssets.DisabledIDs
		} else {
			next.PublicAssets.DisabledIDs = cleanStringList(request.PublicAssets.DisabledIDs)
		}
	} else if manifestMode == "cleared" {
		next.PublicAssets.Items = []StudioPublicAssetItem{}
		if !disabledIdsPresent && state == studioConfigStateConfigured {
			next.PublicAssets.DisabledIDs = prev.PublicAssets.DisabledIDs
		} else {
			next.PublicAssets.DisabledIDs = cleanStringList(request.PublicAssets.DisabledIDs)
		}
	}
	now := time.Now()
	nowMs := now.UnixMilli()

	// 内容版本：仅对本次实际提交的有效清单计算；保留原清单时不改动内容版本/更新时间
	if manifestMode == "active" {
		assignStudioAssetContentVersions(&next, &prev, nowMs, state != studioConfigStateConfigured)
	}

	next.SchemaVersion = studioConfigSchemaVersion
	if state == studioConfigStateConfigured {
		next.Revision = prev.Revision + 1
	} else {
		next.Revision = 1
	}
	if preservePublicBlock {
		// 保留原清单状态与 manifestRevision/manifestTotal/clearedAt 等版本语义
	} else if manifestMode == "active" {
		next.PublicAssets.ManifestComplete = true
		next.PublicAssets.ManifestScope = "full"
		next.PublicAssets.ManifestTotal = len(next.PublicAssets.Items)
		next.PublicAssets.ManifestState = studioManifestStateActive
		next.PublicAssets.ClearedAt = 0
		next.PublicAssets.ManifestRevision = fmt.Sprintf("%d", next.Revision)
	} else if manifestMode == "cleared" {
		next.PublicAssets.ManifestComplete = true
		next.PublicAssets.ManifestScope = "full"
		next.PublicAssets.ManifestTotal = 0
		next.PublicAssets.ManifestState = studioManifestStateCleared
		next.PublicAssets.ClearedAt = nowMs
		next.PublicAssets.ManifestRevision = fmt.Sprintf("%d", next.Revision)
	}
	next.UpdatedAt = nowMs
	next.Version = now.Format("2006.01.02.150405")
	if state == studioConfigStateConfigured && next.Version == prev.Version {
		// 同一秒内连续保存：附加 revision 保证 version 唯一，条件写仍能识别变化
		next.Version = fmt.Sprintf("%s.%d", next.Version, next.Revision)
	}

	payload, err := json.Marshal(next)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	updated, err := model.UpdateOptionIfUnchanged(studioConfigOptionKey, raw, string(payload))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !updated {
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("studio config was updated by someone else: please refresh and merge"))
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