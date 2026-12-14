package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// 统一热点与爆款搜索网关（上游：TikHub API）
// 配置来源（优先级从高到低）：
//   1. 环境变量 XCY_TIKHUB_BASE_URL / XCY_TIKHUB_TOKEN
//   2. 后台选项 xiaocong.tikhub_base_url / xiaocong.tikhub_token
const (
	xiaocongTikHubDefaultBase  = "https://api.tikhub.io"
	xiaocongHotSearchCacheTTL  = 10 * time.Minute
	xiaocongVideoSearchCacheTTL = 30 * time.Minute
)

type xiaocongHotspotCacheEntry struct {
	expiresAt time.Time
	payload   map[string]any
}

var (
	xiaocongHotspotCacheMu sync.RWMutex
	xiaocongHotspotCache   = map[string]xiaocongHotspotCacheEntry{}
	xiaocongTikHubClient   = &http.Client{Timeout: 30 * time.Second}
)

func xiaocongTikHubConfig() (base string, token string, err error) {
	base = strings.TrimRight(xiaocongComfySetting("XCY_TIKHUB_BASE_URL", "xiaocong.tikhub_base_url", xiaocongTikHubDefaultBase), "/")
	token = xiaocongComfySetting("XCY_TIKHUB_TOKEN", "xiaocong.tikhub_token", "")
	if base == "" {
		base = xiaocongTikHubDefaultBase
	}
	if token == "" {
		return "", "", fmt.Errorf("TikHub 令牌未配置（请配置环境变量 XCY_TIKHUB_TOKEN 或后台选项 xiaocong.tikhub_token）")
	}
	return base, token, nil
}

func xiaocongHotspotCacheGet(key string) (map[string]any, bool) {
	xiaocongHotspotCacheMu.RLock()
	entry, ok := xiaocongHotspotCache[key]
	xiaocongHotspotCacheMu.RUnlock()
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, false
	}
	return entry.payload, true
}

func xiaocongHotspotCacheSet(key string, payload map[string]any, ttl time.Duration) {
	xiaocongHotspotCacheMu.Lock()
	defer xiaocongHotspotCacheMu.Unlock()
	if len(xiaocongHotspotCache) > 400 {
		now := time.Now()
		for k, v := range xiaocongHotspotCache {
			if now.After(v.expiresAt) {
				delete(xiaocongHotspotCache, k)
			}
		}
	}
	xiaocongHotspotCache[key] = xiaocongHotspotCacheEntry{
		expiresAt: time.Now().Add(ttl),
		payload:   payload,
	}
}

func xiaocongTikHubCall(method, url, token string, body any) (map[string]any, int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return nil, 0, err
	}
	if strings.HasPrefix(strings.ToLower(token), "bearer ") {
		req.Header.Set("Authorization", token)
	} else {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "XiaocongAPI/1.0")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := xiaocongTikHubClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("TikHub 返回非 JSON（HTTP %d）: %s", resp.StatusCode, truncateForError(raw))
	}
	if resp.StatusCode >= 400 {
		msg := strings.TrimSpace(asString(parsed["message_zh"]))
		if msg == "" {
			msg = strings.TrimSpace(asString(parsed["message"]))
		}
		if msg == "" {
			msg = strings.TrimSpace(asString(parsed["detail"]))
		}
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return parsed, resp.StatusCode, fmt.Errorf("TikHub 请求失败: %s", msg)
	}
	return parsed, resp.StatusCode, nil
}

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func asSlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

func asString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == math.Trunc(t) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case json.Number:
		return t.String()
	default:
		return ""
	}
}

func asInt64(v any) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case int64:
		return t
	case int:
		return int64(t)
	case json.Number:
		n, _ := t.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return n
	default:
		return 0
	}
}

func firstNonEmptyURL(v any) string {
	for _, item := range asSlice(v) {
		u := strings.TrimSpace(asString(item))
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
			return u
		}
	}
	return ""
}

// GetXiaocongDouyinHotSearch GET /v1/xiaocong/hotspot/douyin/hot-search
func GetXiaocongDouyinHotSearch(c *gin.Context) {
	noCache := strings.EqualFold(strings.TrimSpace(c.Query("no_cache")), "true") || c.Query("no_cache") == "1"
	limit, _ := strconv.Atoi(strings.TrimSpace(c.Query("limit")))
	if limit <= 0 || limit > 60 {
		limit = 30
	}

	cacheKey := "douyin:hot_search"
	if !noCache {
		if cached, ok := xiaocongHotspotCacheGet(cacheKey); ok {
			out := cloneShallowMap(cached)
			out["cached"] = true
			if items, ok := out["items"].([]map[string]any); ok && len(items) > limit {
				out["items"] = items[:limit]
				out["count"] = limit
			}
			c.JSON(http.StatusOK, out)
			return
		}
	}

	base, token, err := xiaocongTikHubConfig()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "error": err.Error()})
		return
	}

	raw, status, err := xiaocongTikHubCall(http.MethodGet, base+"/api/v1/douyin/web/fetch_hot_search_result", token, nil)
	if err != nil {
		code := http.StatusBadGateway
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			code = http.StatusBadGateway
		}
		c.JSON(code, gin.H{"success": false, "error": err.Error()})
		return
	}

	dataObj := asMap(raw["data"])
	wordList := asSlice(dataObj["word_list"])
	if len(wordList) == 0 && dataObj != nil {
		if inner := asMap(dataObj["data"]); inner != nil {
			wordList = asSlice(inner["word_list"])
		}
	}

	items := make([]map[string]any, 0, len(wordList))
	for _, entry := range wordList {
		m := asMap(entry)
		if m == nil {
			continue
		}
		word := strings.TrimSpace(asString(m["word"]))
		if word == "" {
			continue
		}
		items = append(items, map[string]any{
			"rank":        len(items) + 1,
			"word":        word,
			"hot_value":   asInt64(m["hot_value"]),
			"label":       asInt64(m["label"]),
			"sentence_id": strings.TrimSpace(asString(m["sentence_id"])),
		})
	}

	payload := map[string]any{
		"success": true,
		"source":  "tikhub",
		"cached":  false,
		"count":   len(items),
		"items":   items,
	}
	if len(items) > 0 {
		xiaocongHotspotCacheSet(cacheKey, payload, xiaocongHotSearchCacheTTL)
	}

	out := cloneShallowMap(payload)
	if len(items) > limit {
		out["items"] = items[:limit]
		out["count"] = limit
	}
	c.JSON(http.StatusOK, out)
}

type xiaocongDouyinVideoSearchReq struct {
	Keyword     string `json:"keyword"`
	SortType    string `json:"sort_type"`    // "0": 综合, "1": 最多点赞, "2": 最新发布
	PublishTime string `json:"publish_time"` // "0": 不限, "1": 1天, "7": 7天, "180": 半年
	Days        int    `json:"days"`         // 可选二次时间过滤（如 30 表示优先筛近30天）
	Limit       int    `json:"limit"`        // 返回条数，默认 10
	Cursor      int    `json:"cursor"`
	NoCache     bool   `json:"no_cache"`
}

// PostXiaocongDouyinVideoSearch POST /v1/xiaocong/hotspot/douyin/video-search
func PostXiaocongDouyinVideoSearch(c *gin.Context) {
	var req xiaocongDouyinVideoSearchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "请求参数格式错误: " + err.Error()})
		return
	}
	keyword := strings.TrimSpace(req.Keyword)
	if keyword == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "keyword 不能为空"})
		return
	}
	sortType := strings.TrimSpace(req.SortType)
	if sortType != "0" && sortType != "1" && sortType != "2" {
		sortType = "1"
	}
	publishTime := strings.TrimSpace(req.PublishTime)
	if publishTime != "0" && publishTime != "1" && publishTime != "7" && publishTime != "180" {
		if req.Days > 0 && req.Days <= 1 {
			publishTime = "1"
		} else if req.Days > 1 && req.Days <= 7 {
			publishTime = "7"
		} else {
			publishTime = "180"
		}
	}
	limit := req.Limit
	if limit <= 0 || limit > 30 {
		limit = 10
	}

	cacheKey := fmt.Sprintf("douyin:video_search:%s:%s:%s:%d:%d", keyword, sortType, publishTime, req.Days, req.Cursor)
	if !req.NoCache {
		if cached, ok := xiaocongHotspotCacheGet(cacheKey); ok {
			out := cloneShallowMap(cached)
			out["cached"] = true
			if items, ok := out["items"].([]map[string]any); ok && len(items) > limit {
				out["items"] = items[:limit]
				out["count"] = limit
			}
			c.JSON(http.StatusOK, out)
			return
		}
	}

	base, token, err := xiaocongTikHubConfig()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "error": err.Error()})
		return
	}

	tikhubBody := map[string]any{
		"keyword":         keyword,
		"cursor":          req.Cursor,
		"sort_type":       sortType,
		"publish_time":    publishTime,
		"filter_duration": "0",
		"content_type":    "1",
		"search_id":       "",
		"backtrace":       "",
	}
	raw, _, err := xiaocongTikHubCall(http.MethodPost, base+"/api/v1/douyin/search/fetch_video_search_v1", token, tikhubBody)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": err.Error()})
		return
	}

	dataObj := asMap(raw["data"])
	rawList := asSlice(dataObj["data"])
	if len(rawList) == 0 && dataObj != nil {
		rawList = asSlice(dataObj["aweme_list"])
	}
	if len(rawList) == 0 && dataObj != nil {
		rawList = asSlice(dataObj["business_data"])
	}

	type videoRow struct {
		awemeID      string
		title        string
		author       string
		diggCount    int64
		commentCount int64
		shareCount   int64
		collectCount int64
		createTime   int64
		durationMs   int64
		playURL      string
		shareURL     string
		coverURL     string
	}

	seen := map[string]bool{}
	rows := make([]videoRow, 0, len(rawList))
	for _, entry := range rawList {
		m := asMap(entry)
		if m == nil {
			continue
		}
		aw := asMap(m["aweme_info"])
		if aw == nil {
			if inner := asMap(m["data"]); inner != nil {
				aw = asMap(inner["aweme_info"])
			}
		}
		if aw == nil && strings.TrimSpace(asString(m["aweme_id"])) != "" {
			aw = m
		}
		if aw == nil {
			continue
		}
		awemeID := strings.TrimSpace(asString(aw["aweme_id"]))
		desc := strings.TrimSpace(strings.ReplaceAll(asString(aw["desc"]), "\n", " "))
		if awemeID == "" || desc == "" || seen[awemeID] {
			continue
		}
		seen[awemeID] = true

		stats := asMap(aw["statistics"])
		authorObj := asMap(aw["author"])
		videoObj := asMap(aw["video"])
		playAddr := asMap(videoObj["play_addr"])
		coverObj := asMap(videoObj["cover"])

		shareURL := strings.TrimSpace(asString(aw["share_url"]))
		if shareURL == "" {
			shareURL = fmt.Sprintf("https://www.douyin.com/video/%s", awemeID)
		}

		rows = append(rows, videoRow{
			awemeID:      awemeID,
			title:        desc,
			author:       strings.TrimSpace(asString(authorObj["nickname"])),
			diggCount:    asInt64(stats["digg_count"]),
			commentCount: asInt64(stats["comment_count"]),
			shareCount:   asInt64(stats["share_count"]),
			collectCount: asInt64(stats["collect_count"]),
			createTime:   asInt64(aw["create_time"]),
			durationMs:   asInt64(videoObj["duration"]),
			playURL:      firstNonEmptyURL(playAddr["url_list"]),
			shareURL:     shareURL,
			coverURL:     firstNonEmptyURL(coverObj["url_list"]),
		})
	}

	// 如指定 days（例如 30 天），优先保留时间窗内高赞；若时间窗内不足 3 条则保留全部按赞排序避免空榜
	if req.Days > 0 && len(rows) > 0 {
		cutoff := time.Now().Add(-time.Duration(req.Days) * 24 * time.Hour).Unix()
		filtered := make([]videoRow, 0, len(rows))
		for _, r := range rows {
			if r.createTime >= cutoff {
				filtered = append(filtered, r)
			}
		}
		if len(filtered) >= 3 {
			rows = filtered
		}
	}

	if sortType == "1" {
		sort.SliceStable(rows, func(i, j int) bool {
			return rows[i].diggCount > rows[j].diggCount
		})
	} else if sortType == "2" {
		sort.SliceStable(rows, func(i, j int) bool {
			return rows[i].createTime > rows[j].createTime
		})
	}

	var maxDigg int64 = 1
	for _, r := range rows {
		if r.diggCount > maxDigg {
			maxDigg = r.diggCount
		}
	}

	items := make([]map[string]any, 0, len(rows))
	for i, r := range rows {
		publishDate := ""
		if r.createTime > 0 {
			publishDate = time.Unix(r.createTime, 0).Format("2006-01-02")
		}
		heat := int(math.Round(float64(r.diggCount) / float64(maxDigg) * 100))
		if heat < 1 && r.diggCount > 0 {
			heat = 1
		}
		items = append(items, map[string]any{
			"rank":          i + 1,
			"aweme_id":      r.awemeID,
			"title":         r.title,
			"author":        r.author,
			"digg_count":    r.diggCount,
			"comment_count": r.commentCount,
			"share_count":   r.shareCount,
			"collect_count": r.collectCount,
			"create_time":   r.createTime,
			"publish_date":  publishDate,
			"duration_ms":   r.durationMs,
			"heat":          heat,
			"play_url":      r.playURL,
			"share_url":     r.shareURL,
			"cover_url":     r.coverURL,
		})
	}

	guideWords := make([]string, 0)
	for _, g := range asSlice(dataObj["guide_search_words"]) {
		gm := asMap(g)
		if gm == nil {
			continue
		}
		w := strings.TrimSpace(asString(gm["word"]))
		if w != "" {
			guideWords = append(guideWords, w)
		}
	}

	payload := map[string]any{
		"success":            true,
		"source":             "tikhub",
		"cached":             false,
		"keyword":            keyword,
		"count":              len(items),
		"cursor":             asInt64(dataObj["cursor"]),
		"has_more":           asInt64(dataObj["has_more"]) == 1,
		"guide_search_words": guideWords,
		"items":              items,
	}
	if len(items) > 0 {
		xiaocongHotspotCacheSet(cacheKey, payload, xiaocongVideoSearchCacheTTL)
	}

	out := cloneShallowMap(payload)
	if len(items) > limit {
		out["items"] = items[:limit]
		out["count"] = limit
	}
	c.JSON(http.StatusOK, out)
}

func cloneShallowMap(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
