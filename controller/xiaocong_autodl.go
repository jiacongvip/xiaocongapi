package controller

// AutoDL.Art 应用实例控制插件。
//
// 用途：在调用自有 ComfyUI 前自动确认实例在线；支持多张卡按并发调度，
// 关机时自动开机，等 ComfyUI 的 /system_stats 就绪后再提交任务。
//
// 配置（环境变量优先，其次 options 表）：
//   XCY_AUTODL_ART_TOKEN        / xiaocong.autodl_art_token        AutoDL 开发者 Token
//   XCY_AUTODL_ART_INSTANCES    / xiaocong.autodl_art_instances    实例 ID 列表，逗号分隔
//   XCY_LOCAL_COMFY_URLS        / xiaocong.local_comfy_urls        每个实例的 ComfyUI 地址，逗号分隔
//   XCY_AUTODL_ART_CONCURRENCY  / xiaocong.autodl_art_concurrency  每张卡最大并发，默认 1
//   XCY_AUTODL_AUTO_FALLBACK_ENABLED / xiaocong.autodl_auto_fallback_enabled  无 5090 时是否自动切其他显卡/地区，默认 false
//   XCY_AUTODL_ART_FALLBACK_INSTANCES / xiaocong.autodl_art_fallback_instances 自动兜底创建的实例，逗号分隔
//   XCY_AUTODL_ART_FALLBACK_URLS / xiaocong.autodl_art_fallback_urls 兜底实例对应的 ComfyUI 地址
//   XCY_AUTODL_AUTO_POWEROFF_ENABLED / xiaocong.autodl_auto_poweroff_enabled 生成完成后是否自动关机，默认 false
//   XCY_AUTODL_AUTO_POWEROFF_DELAY_SEC / xiaocong.autodl_auto_poweroff_delay_sec 生成完成后延迟多少秒关机，默认 300，0 表示立刻
//
// 兼容旧的单实例配置：
//   XCY_AUTODL_ART_INSTANCE / xiaocong.autodl_art_instance
//   XCY_LOCAL_COMFY_URL      / xiaocong.local_comfy_url

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/QuantumNous/new-api/model"
)

const (
	xiaocongAutoDLDefaultBase = "https://www.autodl.art"
	xiaocongAutoDLAPIPrefix   = "/api/v1/adl_dev/dev/instance/pro"
	xiaocongAutoDLPoll        = 3 * time.Second
	xiaocongAutoDLReadyTTL    = 4 * time.Second

	xiaocongAutoDLFallbackEnabledOption   = "xiaocong.autodl_auto_fallback_enabled"
	xiaocongAutoDLFallbackInstancesOption = "xiaocong.autodl_art_fallback_instances"
	xiaocongAutoDLFallbackURLsOption      = "xiaocong.autodl_art_fallback_urls"
	xiaocongAutoDLFallbackMaxOption       = "xiaocong.autodl_auto_fallback_max"
	xiaocongAutoDLFallbackSpecsOption     = "xiaocong.autodl_auto_fallback_gpu_specs"
	xiaocongAutoDLFallbackRegionsOption   = "xiaocong.autodl_auto_fallback_regions"
	xiaocongAutoDLFallbackAppOption       = "xiaocong.autodl_auto_fallback_app_uuid"
	xiaocongAutoDLFallbackVersionOption   = "xiaocong.autodl_auto_fallback_app_version"

	xiaocongAutoDLPowerOffEnabledOption = "xiaocong.autodl_auto_poweroff_enabled"
	xiaocongAutoDLPowerOffDelayOption   = "xiaocong.autodl_auto_poweroff_delay_sec"
	xiaocongAutoDLTokenOption           = "xiaocong.autodl_art_token"
	xiaocongAutoDLInstancesOption       = "xiaocong.autodl_art_instances"
	xiaocongAutoDLComfyURLsOption       = "xiaocong.local_comfy_urls"

	xiaocongAutoDLDefaultFallbackSpecs   = "5090-p,4090D,pro6000-p,v-48g-350w,v-32g-p"
	xiaocongAutoDLDefaultFallbackRegions = "westDC3,beijingDC2"
	xiaocongAutoDLDefaultFallbackApp     = "BmAgGF99mx"
	xiaocongAutoDLDefaultFallbackVersion = "v9.50"
)

var (
	xiaocongAutoDLClient      = &http.Client{Timeout: 30 * time.Second}
	xiaocongAutoDLProbeClient = &http.Client{Timeout: 6 * time.Second}
	errAutoDLNotConfigured    = errors.New("AutoDL 未配置")
	errAutoDLAllUnavailable   = errors.New("所有 AutoDL 实例都不可用")
	xiaocongAutoDLFallbackMu  sync.Mutex
)

type xiaocongAutoDLTarget struct {
	ID             string
	ComfyURL       string
	Base           string
	Token          string
	MaxConcurrency int
}

type xiaocongAutoDLSlot struct {
	Target      xiaocongAutoDLTarget
	Inflight    int
	LastUsed    time.Time
	EnsureMu    sync.Mutex
	PoweringOff bool
	IdleTimer   *time.Timer
	IdleAt      time.Time
}

type xiaocongAutoDLReadyEntry struct {
	Ready bool
	At    time.Time
}

var (
	xiaocongAutoDLPoolMu  sync.Mutex
	xiaocongAutoDLSlots   = map[string]*xiaocongAutoDLSlot{}
	xiaocongAutoDLReady   = map[string]xiaocongAutoDLReadyEntry{}
	xiaocongAutoDLReadyMu sync.Mutex
)

func xiaocongAutoDLSetting(envKey, optionKey, fallback string) string {
	return strings.TrimSpace(xiaocongComfySetting(envKey, optionKey, fallback))
}

func xiaocongAutoDLBaseToken() (base, token string, err error) {
	base = strings.TrimRight(xiaocongAutoDLSetting("XCY_AUTODL_ART_BASE", "xiaocong.autodl_art_base", xiaocongAutoDLDefaultBase), "/")
	token = xiaocongAutoDLSetting("XCY_AUTODL_ART_TOKEN", "xiaocong.autodl_art_token", "")
	if token == "" {
		return base, "", fmt.Errorf("%w：没配置 AutoDL 开发者 Token（xiaocong.autodl_art_token）", errAutoDLNotConfigured)
	}
	return base, token, nil
}

func xiaocongAutoDLConcurrency() int {
	raw := xiaocongAutoDLSetting("XCY_AUTODL_ART_CONCURRENCY", "xiaocong.autodl_art_concurrency", "1")
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		n = 1
	}
	if n > 16 {
		n = 16
	}
	return n
}

func splitNonEmpty(raw string) []string {
	out := []string{}
	for _, item := range strings.Split(raw, ",") {
		if v := strings.TrimSpace(item); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// xiaocongAutoDLParseTargets 解析一组实例 ID 和 ComfyUI 地址。
func xiaocongAutoDLParseTargets(base, token, idsRaw, urlsRaw, optionHint string, maxConcurrency int) ([]xiaocongAutoDLTarget, error) {
	out := []xiaocongAutoDLTarget{}

	// 支持 "id|url;id|url" 这种成对写法，避免实例和地址错位。
	if strings.Contains(idsRaw, "|") {
		for _, item := range strings.Split(idsRaw, ";") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			parts := strings.SplitN(item, "|", 2)
			id := strings.TrimSpace(parts[0])
			comfy := ""
			if len(parts) > 1 {
				comfy = strings.TrimRight(strings.TrimSpace(parts[1]), "/")
			}
			if id == "" || comfy == "" {
				return nil, fmt.Errorf("AutoDL 实例配置格式错误，应为 id|comfy_url：%s", item)
			}
			out = append(out, xiaocongAutoDLTarget{
				ID: id, ComfyURL: comfy, Base: base, Token: token,
				MaxConcurrency: maxConcurrency,
			})
		}
		return out, nil
	}

	ids := splitNonEmpty(idsRaw)
	urls := splitNonEmpty(urlsRaw)
	if len(ids) == 0 {
		return nil, nil
	}
	if len(urls) == 0 {
		return nil, fmt.Errorf("AutoDL 实例 %s 没有配置 ComfyUI 地址（%s）", strings.Join(ids, ", "), optionHint)
	}
	if len(urls) != len(ids) {
		if len(ids) == 1 {
			urls = urls[:1]
		} else {
			return nil, fmt.Errorf("AutoDL 实例数与 ComfyUI 地址数不一致：%d 个实例，%d 个地址（%s）", len(ids), len(urls), optionHint)
		}
	}
	for i, id := range ids {
		out = append(out, xiaocongAutoDLTarget{
			ID: id, ComfyURL: strings.TrimRight(urls[i], "/"), Base: base, Token: token,
			MaxConcurrency: maxConcurrency,
		})
	}
	return out, nil
}

func xiaocongAutoDLFallbackBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "on", "yes", "enabled":
		return true
	}
	return false
}

func xiaocongAutoDLFallbackEnabled() bool {
	raw := xiaocongAutoDLSetting("XCY_AUTODL_AUTO_FALLBACK_ENABLED", xiaocongAutoDLFallbackEnabledOption, "false")
	return xiaocongAutoDLFallbackBool(raw)
}

func xiaocongAutoDLFallbackMax() int {
	raw := xiaocongAutoDLSetting("XCY_AUTODL_AUTO_FALLBACK_MAX", xiaocongAutoDLFallbackMaxOption, "1")
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		n = 1
	}
	if n > 4 {
		n = 4
	}
	return n
}

func xiaocongAutoDLFallbackOptions() (ids []string, urls []string) {
	ids = splitNonEmpty(xiaocongAutoDLSetting("XCY_AUTODL_ART_FALLBACK_INSTANCES", xiaocongAutoDLFallbackInstancesOption, ""))
	urls = splitNonEmpty(xiaocongAutoDLSetting("XCY_AUTODL_ART_FALLBACK_URLS", xiaocongAutoDLFallbackURLsOption, ""))
	return ids, urls
}

func xiaocongAutoDLPowerOffEnabled() bool {
	raw := xiaocongAutoDLSetting("XCY_AUTODL_AUTO_POWEROFF_ENABLED", xiaocongAutoDLPowerOffEnabledOption, "false")
	return xiaocongAutoDLFallbackBool(raw)
}

func xiaocongAutoDLPowerOffDelaySec() int {
	raw := xiaocongAutoDLSetting("XCY_AUTODL_AUTO_POWEROFF_DELAY_SEC", xiaocongAutoDLPowerOffDelayOption, "300")
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		n = 300
	}
	if n > 86400 {
		n = 86400
	}
	return n
}

func xiaocongAutoDLPowerOffConfigPayload() gin.H {
	scheduled := []gin.H{}
	xiaocongAutoDLPoolMu.Lock()
	for _, slot := range xiaocongAutoDLSlots {
		if slot.IdleAt.IsZero() {
			continue
		}
		scheduled = append(scheduled, gin.H{
			"instance_id": slot.Target.ID,
			"at":          slot.IdleAt.Format(time.RFC3339),
		})
	}
	xiaocongAutoDLPoolMu.Unlock()
	return gin.H{
		"enabled":   xiaocongAutoDLPowerOffEnabled(),
		"delay_sec": xiaocongAutoDLPowerOffDelaySec(),
		"scheduled": scheduled,
	}
}

func xiaocongAutoDLCancelIdlePowerOff(slot *xiaocongAutoDLSlot) {
	if slot == nil {
		return
	}
	xiaocongAutoDLPoolMu.Lock()
	if slot.IdleTimer != nil {
		slot.IdleTimer.Stop()
		slot.IdleTimer = nil
	}
	slot.IdleAt = time.Time{}
	xiaocongAutoDLPoolMu.Unlock()
}

func xiaocongAutoDLCancelAllIdlePowerOff() {
	xiaocongAutoDLPoolMu.Lock()
	for _, slot := range xiaocongAutoDLSlots {
		if slot.IdleTimer != nil {
			slot.IdleTimer.Stop()
			slot.IdleTimer = nil
		}
		slot.IdleAt = time.Time{}
	}
	xiaocongAutoDLPoolMu.Unlock()
}

func xiaocongAutoDLIdlePowerOff(slot *xiaocongAutoDLSlot) {
	if slot == nil {
		return
	}
	if !xiaocongAutoDLPowerOffEnabled() {
		xiaocongAutoDLCancelIdlePowerOff(slot)
		return
	}

	xiaocongAutoDLPoolMu.Lock()
	slot.IdleTimer = nil
	slot.IdleAt = time.Time{}
	if slot.Inflight > 0 || slot.PoweringOff {
		xiaocongAutoDLPoolMu.Unlock()
		return
	}
	slot.PoweringOff = true
	target := slot.Target
	xiaocongAutoDLPoolMu.Unlock()

	if err := xiaocongAutoDLPowerOffFor(target.Base, target.Token, target.ID); err == nil {
		deadline := time.Now().Add(30 * time.Second)
		for {
			state, _ := xiaocongAutoDLStatusFor(target.Base, target.Token, target.ID)
			if state == "shutdown" || state == "stopped" || state == "off" || state == "exited" {
				break
			}
			if time.Now().After(deadline) {
				break
			}
			time.Sleep(2 * time.Second)
		}
		xiaocongAutoDLReadyMu.Lock()
		delete(xiaocongAutoDLReady, target.ComfyURL)
		xiaocongAutoDLReadyMu.Unlock()
	}

	xiaocongAutoDLPoolMu.Lock()
	slot.PoweringOff = false
	slot.LastUsed = time.Now()
	xiaocongAutoDLPoolMu.Unlock()
}

func xiaocongAutoDLScheduleIdlePowerOff(slot *xiaocongAutoDLSlot) {
	if slot == nil || !xiaocongAutoDLPowerOffEnabled() {
		return
	}
	delay := xiaocongAutoDLPowerOffDelaySec()

	xiaocongAutoDLPoolMu.Lock()
	if slot.Inflight > 0 || slot.PoweringOff {
		xiaocongAutoDLPoolMu.Unlock()
		return
	}
	if slot.IdleTimer != nil {
		slot.IdleTimer.Stop()
	}
	slot.IdleAt = time.Now().Add(time.Duration(delay) * time.Second)
	slot.IdleTimer = time.AfterFunc(time.Duration(delay)*time.Second, func() {
		xiaocongAutoDLIdlePowerOff(slot)
	})
	xiaocongAutoDLPoolMu.Unlock()
}

func xiaocongAutoDLFallbackConfigPayload() gin.H {
	ids, urls := xiaocongAutoDLFallbackOptions()
	return gin.H{
		"enabled":   xiaocongAutoDLFallbackEnabled(),
		"max":       xiaocongAutoDLFallbackMax(),
		"count":     len(ids),
		"instances": ids,
		"urls":      urls,
		"gpu_specs": xiaocongAutoDLSetting("XCY_AUTODL_AUTO_FALLBACK_GPU_SPECS", xiaocongAutoDLFallbackSpecsOption, xiaocongAutoDLDefaultFallbackSpecs),
		"regions":   xiaocongAutoDLSetting("XCY_AUTODL_AUTO_FALLBACK_REGIONS", xiaocongAutoDLFallbackRegionsOption, xiaocongAutoDLDefaultFallbackRegions),
	}
}

func xiaocongAutoDLAppendFallback(instanceID, comfyURL string) error {
	ids, urls := xiaocongAutoDLFallbackOptions()
	for _, id := range ids {
		if id == instanceID {
			return nil
		}
	}
	if len(ids) != len(urls) {
		return fmt.Errorf("兜底实例配置不一致：%d 个实例，%d 个地址，请先修正 %s 和 %s", len(ids), len(urls), xiaocongAutoDLFallbackInstancesOption, xiaocongAutoDLFallbackURLsOption)
	}
	ids = append(ids, instanceID)
	urls = append(urls, strings.TrimRight(comfyURL, "/"))
	return model.UpdateOptionsBulk(map[string]string{
		xiaocongAutoDLFallbackInstancesOption: strings.Join(ids, ","),
		xiaocongAutoDLFallbackURLsOption:      strings.Join(urls, ","),
	})
}

func xiaocongAutoDLSnapshotFor(base, token, instance string) (map[string]any, error) {
	fullURL := base + xiaocongAutoDLAPIPrefix + "/snapshot?instance_uuid=" + url.QueryEscape(instance)
	data, status, err := xiaocongAutoDLDo("GET", fullURL, token, nil)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("AutoDL 实例详情查询失败（HTTP %d）", status)
	}
	if code := strings.TrimSpace(fmt.Sprint(data["code"])); code != "" && !strings.EqualFold(code, "Success") {
		msg := strings.TrimSpace(fmt.Sprint(data["msg"]))
		if msg == "" {
			msg = "AutoDL 实例详情查询失败"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	snap, ok := data["data"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("AutoDL 实例详情返回格式异常")
	}
	return snap, nil
}

func xiaocongAutoDLSnapshotComfyURL(snap map[string]any) string {
	for _, key := range []string{"service_6006_domain", "service_6006_address"} {
		if v := strings.TrimSpace(fmt.Sprint(snap[key])); v != "" && v != "<nil>" {
			if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
				return strings.TrimRight(v, "/")
			}
			return "https://" + strings.TrimRight(v, "/")
		}
	}
	return ""
}

// xiaocongAutoDLCreateFallbackInstance 只在开关打开且现有池全部不可用时调用。
// 候选显卡/地区按顺序串行尝试，最多成功创建一台，避免并发创建产生多份计费实例。
func xiaocongAutoDLCreateFallbackInstance(ctx context.Context) (bool, error) {
	if !xiaocongAutoDLFallbackEnabled() {
		return false, fmt.Errorf("自动切卡开关未打开")
	}
	max := xiaocongAutoDLFallbackMax()
	if max <= 0 {
		return false, fmt.Errorf("自动兜底实例上限为 0，已跳过创建")
	}

	xiaocongAutoDLFallbackMu.Lock()
	defer xiaocongAutoDLFallbackMu.Unlock()

	idsBefore, _ := xiaocongAutoDLFallbackOptions()
	if len(idsBefore) >= max {
		return false, fmt.Errorf("自动兜底实例已达到上限 %d 台，不再新建", max)
	}

	base, token, err := xiaocongAutoDLBaseToken()
	if err != nil {
		return false, err
	}
	specs := splitNonEmpty(xiaocongAutoDLSetting("XCY_AUTODL_AUTO_FALLBACK_GPU_SPECS", xiaocongAutoDLFallbackSpecsOption, xiaocongAutoDLDefaultFallbackSpecs))
	regions := splitNonEmpty(xiaocongAutoDLSetting("XCY_AUTODL_AUTO_FALLBACK_REGIONS", xiaocongAutoDLFallbackRegionsOption, xiaocongAutoDLDefaultFallbackRegions))
	if len(specs) == 0 {
		specs = splitNonEmpty(xiaocongAutoDLDefaultFallbackSpecs)
	}
	if len(regions) == 0 {
		regions = splitNonEmpty(xiaocongAutoDLDefaultFallbackRegions)
	}
	appUUID := xiaocongAutoDLSetting("XCY_AUTODL_AUTO_FALLBACK_APP_UUID", xiaocongAutoDLFallbackAppOption, xiaocongAutoDLDefaultFallbackApp)
	appVersion := xiaocongAutoDLSetting("XCY_AUTODL_AUTO_FALLBACK_APP_VERSION", xiaocongAutoDLFallbackVersionOption, xiaocongAutoDLDefaultFallbackVersion)

	instanceName := "xiaocong-fb-" + time.Now().Format("0102-1504")
	var attempts []string
	var lastErr error

	for _, spec := range specs {
		for _, region := range regions {
			if err := ctx.Err(); err != nil {
				return false, err
			}
			body := gin.H{
				"data_center_list":         []string{region},
				"req_gpu_amount":           1,
				"expand_system_disk_by_gb": 0,
				"gpu_spec_uuid":            spec,
				"application_uuid":         appUUID,
				"application_version":      appVersion,
				"instance_name":            instanceName,
			}
			data, status, callErr := xiaocongAutoDLDo("POST", base+xiaocongAutoDLAPIPrefix+"/create", token, body)
			if callErr != nil {
				lastErr = callErr
				attempts = append(attempts, fmt.Sprintf("%s/%s 请求失败: %v", spec, region, callErr))
				continue
			}
			code := strings.TrimSpace(fmt.Sprint(data["code"]))
			if status >= 400 || (code != "" && !strings.EqualFold(code, "Success")) {
				msg := strings.TrimSpace(fmt.Sprint(data["msg"]))
				if msg == "" || msg == "<nil>" {
					msg = fmt.Sprintf("HTTP %d", status)
				}
				lastErr = fmt.Errorf("%s", msg)
				attempts = append(attempts, fmt.Sprintf("%s/%s: %s", spec, region, msg))
				if strings.Contains(strings.ToLower(msg), "insufficientbalance") || strings.Contains(msg, "余额不足") {
					return false, fmt.Errorf("AutoDL 余额不足，已停止自动切卡：%s", msg)
				}
				continue
			}

			instanceID := strings.TrimSpace(fmt.Sprint(data["data"]))
			if instanceID == "" || instanceID == "<nil>" {
				lastErr = fmt.Errorf("AutoDL 创建成功但没返回实例 ID")
				continue
			}
			attempts = append(attempts, fmt.Sprintf("%s/%s -> %s", spec, region, instanceID))

			// 实例刚创建时详情页可能还没生成代理域名，轮询等待。
			snapDeadline := time.Now().Add(120 * time.Second)
			for {
				snap, snapErr := xiaocongAutoDLSnapshotFor(base, token, instanceID)
				if snapErr == nil {
					if comfyURL := xiaocongAutoDLSnapshotComfyURL(snap); comfyURL != "" {
						if err := xiaocongAutoDLAppendFallback(instanceID, comfyURL); err != nil {
							_ = xiaocongAutoDLPowerOffFor(base, token, instanceID)
							return false, fmt.Errorf("兜底实例 %s 创建成功但写入配置失败，已关机：%w", instanceID, err)
						}
						return true, nil
					}
				}
				if time.Now().After(snapDeadline) {
					_ = xiaocongAutoDLPowerOffFor(base, token, instanceID)
					return false, fmt.Errorf("兜底实例 %s 创建后 120 秒内没拿到 ComfyUI 地址，已关机避免继续计费", instanceID)
				}
				select {
				case <-ctx.Done():
					_ = xiaocongAutoDLPowerOffFor(base, token, instanceID)
					return false, ctx.Err()
				case <-time.After(3 * time.Second):
				}
			}
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("没有可尝试的候选配置")
	}
	return false, fmt.Errorf("自动切卡失败（已尝试 %s）：%w", strings.Join(attempts, "；"), lastErr)
}

func xiaocongAutoDLTargetKey(targets []xiaocongAutoDLTarget) map[string]bool {
	seen := make(map[string]bool, len(targets))
	for _, t := range targets {
		seen[t.ID] = true
	}
	return seen
}

// xiaocongAutoDLTargets 读取多实例配置；没有多实例配置时回退到旧的单实例配置。
// 开关打开时，会把自动兜底创建的实例一并并入同一调度池，实现并列调度。
func xiaocongAutoDLTargets() ([]xiaocongAutoDLTarget, error) {
	base, token, err := xiaocongAutoDLBaseToken()
	if err != nil {
		return nil, err
	}

	idsRaw := xiaocongAutoDLSetting("XCY_AUTODL_ART_INSTANCES", "xiaocong.autodl_art_instances", "")
	if idsRaw == "" {
		idsRaw = xiaocongAutoDLSetting("XCY_AUTODL_ART_INSTANCE", "xiaocong.autodl_art_instance", "")
	}
	if idsRaw == "" {
		return nil, fmt.Errorf("%w：没配置 AutoDL 实例 ID（xiaocong.autodl_art_instances）", errAutoDLNotConfigured)
	}

	urlsRaw := xiaocongAutoDLSetting("XCY_LOCAL_COMFY_URLS", "xiaocong.local_comfy_urls", "")
	if urlsRaw == "" {
		urlsRaw = xiaocongAutoDLSetting("XCY_LOCAL_COMFY_URL", "xiaocong.local_comfy_url", "")
	}

	maxConcurrency := xiaocongAutoDLConcurrency()
	out, err := xiaocongAutoDLParseTargets(base, token, idsRaw, urlsRaw, "xiaocong.local_comfy_urls", maxConcurrency)
	if err != nil {
		return nil, err
	}

	if xiaocongAutoDLFallbackEnabled() {
		fbIDs := xiaocongAutoDLSetting("XCY_AUTODL_ART_FALLBACK_INSTANCES", xiaocongAutoDLFallbackInstancesOption, "")
		fbURLs := xiaocongAutoDLSetting("XCY_AUTODL_ART_FALLBACK_URLS", xiaocongAutoDLFallbackURLsOption, "")
		fb, fbErr := xiaocongAutoDLParseTargets(base, token, fbIDs, fbURLs, xiaocongAutoDLFallbackURLsOption, maxConcurrency)
		if fbErr == nil {
			seen := xiaocongAutoDLTargetKey(out)
			for _, t := range fb {
				if !seen[t.ID] {
					out = append(out, t)
					seen[t.ID] = true
				}
			}
		}
	}
	return out, nil
}

func xiaocongAutoDLSlotKey(t xiaocongAutoDLTarget) string {
	return t.ID + "|" + t.ComfyURL
}

func xiaocongAutoDLGetSlot(t xiaocongAutoDLTarget) *xiaocongAutoDLSlot {
	key := xiaocongAutoDLSlotKey(t)
	xiaocongAutoDLPoolMu.Lock()
	defer xiaocongAutoDLPoolMu.Unlock()
	slot, ok := xiaocongAutoDLSlots[key]
	if !ok {
		slot = &xiaocongAutoDLSlot{Target: t}
		xiaocongAutoDLSlots[key] = slot
	}
	slot.Target = t
	return slot
}

func xiaocongAutoDLReleaseSlot(slot *xiaocongAutoDLSlot) {
	if slot == nil {
		return
	}
	xiaocongAutoDLPoolMu.Lock()
	if slot.Inflight > 0 {
		slot.Inflight--
	}
	slot.LastUsed = time.Now()
	xiaocongAutoDLPoolMu.Unlock()
}

// xiaocongAutoDLReleaseSlotIdle 在生成任务结束后释放槽位，并按后台配置安排延迟关机。
func xiaocongAutoDLReleaseSlotIdle(slot *xiaocongAutoDLSlot) {
	if slot == nil {
		return
	}
	xiaocongAutoDLReleaseSlot(slot)
	xiaocongAutoDLScheduleIdlePowerOff(slot)
}

func xiaocongAutoDLDo(method, fullURL, token string, body any) (map[string]any, int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, fullURL, reader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := xiaocongAutoDLClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("AutoDL 返回的不是 JSON（HTTP %d）: %s", resp.StatusCode, truncateForError(raw))
	}
	return data, resp.StatusCode, nil
}

func xiaocongAutoDLStatusFor(base, token, instance string) (string, error) {
	fullURL := base + xiaocongAutoDLAPIPrefix + "/status?instance_uuid=" + url.QueryEscape(instance)
	data, status, err := xiaocongAutoDLDo("GET", fullURL, token, nil)
	if err != nil {
		return "", err
	}
	if status >= 400 {
		return "", fmt.Errorf("AutoDL 状态查询失败（HTTP %d）", status)
	}
	if code := strings.TrimSpace(fmt.Sprint(data["code"])); code != "" && !strings.EqualFold(code, "Success") {
		msg := strings.TrimSpace(fmt.Sprint(data["msg"]))
		if msg == "" {
			msg = "AutoDL 状态查询失败"
		}
		return "", fmt.Errorf("%s", msg)
	}
	return strings.ToLower(strings.TrimSpace(fmt.Sprint(data["data"]))), nil
}

func xiaocongAutoDLPowerOnFor(base, token, instance string) error {
	data, status, err := xiaocongAutoDLDo("POST", base+xiaocongAutoDLAPIPrefix+"/power_on", token, gin.H{
		"instance_uuid": instance,
		"payload":       "gpu",
	})
	if err != nil {
		return err
	}
	if status >= 400 {
		return fmt.Errorf("AutoDL 开机失败（HTTP %d）", status)
	}
	if code := strings.TrimSpace(fmt.Sprint(data["code"])); code != "" && !strings.EqualFold(code, "Success") {
		msg := strings.TrimSpace(fmt.Sprint(data["msg"]))
		if msg == "" {
			msg = "AutoDL 开机失败"
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func xiaocongAutoDLPowerOffFor(base, token, instance string) error {
	data, status, err := xiaocongAutoDLDo("POST", base+xiaocongAutoDLAPIPrefix+"/power_off", token, gin.H{
		"instance_uuid": instance,
	})
	if err != nil {
		return err
	}
	if status >= 400 {
		return fmt.Errorf("AutoDL 关机失败（HTTP %d）", status)
	}
	if code := strings.TrimSpace(fmt.Sprint(data["code"])); code != "" && !strings.EqualFold(code, "Success") {
		msg := strings.TrimSpace(fmt.Sprint(data["msg"]))
		if msg == "" {
			msg = "AutoDL 关机失败"
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func xiaocongAutoDLProbeReady(comfyURL string) bool {
	if comfyURL == "" {
		return false
	}
	req, err := http.NewRequest("GET", strings.TrimRight(comfyURL, "/")+"/system_stats", nil)
	if err != nil {
		return false
	}
	resp, err := xiaocongAutoDLProbeClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func xiaocongAutoDLReadyCached(comfyURL string, force bool) bool {
	xiaocongAutoDLReadyMu.Lock()
	entry, ok := xiaocongAutoDLReady[comfyURL]
	xiaocongAutoDLReadyMu.Unlock()
	if ok && !force && time.Since(entry.At) < xiaocongAutoDLReadyTTL {
		return entry.Ready
	}
	ready := xiaocongAutoDLProbeReady(comfyURL)
	xiaocongAutoDLReadyMu.Lock()
	xiaocongAutoDLReady[comfyURL] = xiaocongAutoDLReadyEntry{Ready: ready, At: time.Now()}
	xiaocongAutoDLReadyMu.Unlock()
	return ready
}

func xiaocongAutoDLProbeMany(targets []xiaocongAutoDLTarget) map[string]bool {
	out := map[string]bool{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, t := range targets {
		t := t
		wg.Add(1)
		go func() {
			defer wg.Done()
			ready := xiaocongAutoDLReadyCached(t.ComfyURL, false)
			mu.Lock()
			out[t.ComfyURL] = ready
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

func xiaocongAutoDLWait() time.Duration {
	raw := xiaocongAutoDLSetting("XCY_AUTODL_ART_WAIT_SEC", "xiaocong.autodl_art_wait_sec", "180")
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		n = 180
	}
	if n < 30 {
		n = 30
	}
	if n > 600 {
		n = 600
	}
	return time.Duration(n) * time.Second
}

func xiaocongAutoDLEnsureSlot(slot *xiaocongAutoDLSlot) (gin.H, error) {
	xiaocongAutoDLCancelIdlePowerOff(slot)
	t := slot.Target
	if xiaocongAutoDLReadyCached(t.ComfyURL, true) {
		return gin.H{
			"configured":  true,
			"instance_id": t.ID,
			"comfy_url":   t.ComfyURL,
			"status":      "running",
			"action":      "already_running",
			"waited_sec":  0,
		}, nil
	}

	slot.EnsureMu.Lock()
	defer slot.EnsureMu.Unlock()

	if xiaocongAutoDLReadyCached(t.ComfyURL, true) {
		return gin.H{
			"configured":  true,
			"instance_id": t.ID,
			"comfy_url":   t.ComfyURL,
			"status":      "running",
			"action":      "already_running",
			"waited_sec":  0,
		}, nil
	}

	started := time.Now()
	state, err := xiaocongAutoDLStatusFor(t.Base, t.Token, t.ID)
	if err != nil {
		return nil, err
	}
	action := "waiting"
	if state == "shutdown" || state == "stopped" || state == "off" || state == "exited" {
		if err := xiaocongAutoDLPowerOnFor(t.Base, t.Token, t.ID); err != nil {
			return nil, err
		}
		action = "powered_on"
	}

	deadline := time.Now().Add(xiaocongAutoDLWait())
	for {
		if xiaocongAutoDLReadyCached(t.ComfyURL, true) {
			return gin.H{
				"configured":  true,
				"instance_id": t.ID,
				"comfy_url":   t.ComfyURL,
				"status":      "running",
				"action":      action,
				"waited_sec":  int(time.Since(started).Seconds()),
			}, nil
		}
		if time.Now().After(deadline) {
			state, _ := xiaocongAutoDLStatusFor(t.Base, t.Token, t.ID)
			return nil, fmt.Errorf("实例 %s 等待 ComfyUI 就绪超时（当前状态 %s）", t.ID, state)
		}
		time.Sleep(xiaocongAutoDLPoll)
	}
}

// xiaocongAutoDLAcquire 按“就绪优先、负载最低优先”选一张卡并占一个并发槽。
// 所有卡都满时等待槽位释放；AutoDL 未配置时返回 errAutoDLNotConfigured。
func xiaocongAutoDLAcquire(ctx context.Context) (*xiaocongAutoDLSlot, gin.H, error) {
	deadline := time.Now().Add(30 * time.Minute)
	failed := map[string]bool{}
	fallbackTried := false
	var lastErr error

	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}

		targets, err := xiaocongAutoDLTargets()
		if err != nil {
			return nil, nil, err
		}
		ready := xiaocongAutoDLProbeMany(targets)

		xiaocongAutoDLPoolMu.Lock()
		candidates := make([]*xiaocongAutoDLSlot, 0, len(targets))
		for _, t := range targets {
			if failed[t.ID] {
				continue
			}
			key := xiaocongAutoDLSlotKey(t)
			slot, ok := xiaocongAutoDLSlots[key]
			if !ok {
				slot = &xiaocongAutoDLSlot{}
				xiaocongAutoDLSlots[key] = slot
			}
			slot.Target = t
			if !slot.PoweringOff && slot.Inflight < t.MaxConcurrency {
				if slot.IdleTimer != nil {
					slot.IdleTimer.Stop()
					slot.IdleTimer = nil
					slot.IdleAt = time.Time{}
				}
				candidates = append(candidates, slot)
			}
		}
		sort.Slice(candidates, func(i, j int) bool {
			ri := ready[candidates[i].Target.ComfyURL]
			rj := ready[candidates[j].Target.ComfyURL]
			if ri != rj {
				return ri
			}
			if candidates[i].Inflight != candidates[j].Inflight {
				return candidates[i].Inflight < candidates[j].Inflight
			}
			return candidates[i].LastUsed.Before(candidates[j].LastUsed)
		})
		var picked *xiaocongAutoDLSlot
		if len(candidates) > 0 {
			picked = candidates[0]
			picked.Inflight++
			picked.LastUsed = time.Now()
		}
		xiaocongAutoDLPoolMu.Unlock()

		if picked != nil {
			if ready[picked.Target.ComfyURL] {
				return picked, gin.H{
					"configured":  true,
					"instance_id": picked.Target.ID,
					"comfy_url":   picked.Target.ComfyURL,
					"status":      "running",
					"action":      "already_running",
					"waited_sec":  0,
					"inflight":    picked.Inflight,
				}, nil
			}
			wake, err := xiaocongAutoDLEnsureSlot(picked)
			if err == nil {
				wake["inflight"] = picked.Inflight
				return picked, wake, nil
			}
			xiaocongAutoDLReleaseSlot(picked)
			failed[picked.Target.ID] = true
			lastErr = err
			if len(failed) >= len(targets) {
				// 原有池子全部失败时，才允许自动切卡；候选串行创建，成功一台就停。
				if xiaocongAutoDLFallbackEnabled() && !fallbackTried {
					fallbackTried = true
					if created, createErr := xiaocongAutoDLCreateFallbackInstance(ctx); createErr == nil && created {
						continue
					} else if createErr != nil {
						lastErr = fmt.Errorf("%w；自动切卡：%v", errAutoDLAllUnavailable, createErr)
					}
				}
				return nil, nil, fmt.Errorf("%w：%v", errAutoDLAllUnavailable, lastErr)
			}
			continue
		}

		if time.Now().After(deadline) {
			if lastErr != nil {
				return nil, nil, fmt.Errorf("等待 AutoDL 算力超时：%w", lastErr)
			}
			return nil, nil, fmt.Errorf("所有 AutoDL 实例都在忙，等待超时")
		}
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func xiaocongAutoDLTargetByID(id string) (xiaocongAutoDLTarget, bool) {
	targets, err := xiaocongAutoDLTargets()
	if err != nil {
		return xiaocongAutoDLTarget{}, false
	}
	for _, t := range targets {
		if t.ID == id {
			return t, true
		}
	}
	if id == "" && len(targets) > 0 {
		return targets[0], true
	}
	return xiaocongAutoDLTarget{}, false
}

func xiaocongAutoDLStatusPayload() gin.H {
	targets, err := xiaocongAutoDLTargets()
	if err != nil {
		return gin.H{"configured": false, "message": err.Error()}
	}

	type result struct {
		item gin.H
	}
	ch := make(chan result, len(targets))
	for _, t := range targets {
		t := t
		go func() {
			state, statusErr := xiaocongAutoDLStatusFor(t.Base, t.Token, t.ID)
			ready := xiaocongAutoDLReadyCached(t.ComfyURL, false)
			slot := xiaocongAutoDLGetSlot(t)

			xiaocongAutoDLPoolMu.Lock()
			inflight := slot.Inflight
			xiaocongAutoDLPoolMu.Unlock()

			item := gin.H{
				"instance_id":     t.ID,
				"comfy_url":       t.ComfyURL,
				"comfy_ready":     ready,
				"inflight":        inflight,
				"max_concurrency": t.MaxConcurrency,
			}
			if statusErr != nil {
				item["message"] = statusErr.Error()
			} else {
				item["status"] = state
			}
			ch <- result{item: item}
		}()
	}

	instances := make([]gin.H, 0, len(targets))
	for range targets {
		instances = append(instances, (<-ch).item)
	}

	totalInflight := 0
	readyCount := 0
	maxConcurrency := 0
	for _, item := range instances {
		if n, ok := item["inflight"].(int); ok {
			totalInflight += n
		}
		if n, ok := item["max_concurrency"].(int); ok {
			maxConcurrency += n
		}
		if ready, ok := item["comfy_ready"].(bool); ok && ready {
			readyCount++
		}
	}

	payload := gin.H{
		"configured":      true,
		"instances":       instances,
		"total":           len(instances),
		"ready_count":     readyCount,
		"inflight":        totalInflight,
		"max_concurrency": maxConcurrency,
		"auto_fallback":   xiaocongAutoDLFallbackConfigPayload(),
		"auto_poweroff":   xiaocongAutoDLPowerOffConfigPayload(),
	}
	if len(instances) > 0 {
		first := instances[0]
		payload["instance_id"] = first["instance_id"]
		payload["status"] = first["status"]
		payload["comfy_ready"] = first["comfy_ready"]
	}
	return payload
}

func GetXiaocongAutoDLStatus(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"success": true, "autodl": xiaocongAutoDLStatusPayload()})
}

func xiaocongAutoDLEnsureRequest(c *gin.Context) string {
	var req struct {
		InstanceID string `json:"instance_id"`
	}
	_ = c.ShouldBindJSON(&req)
	return strings.TrimSpace(req.InstanceID)
}

func PostXiaocongAutoDLEnsure(c *gin.Context) {
	id := xiaocongAutoDLEnsureRequest(c)
	if id != "" {
		t, ok := xiaocongAutoDLTargetByID(id)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "实例不在当前配置中：" + id})
			return
		}
		wake, err := xiaocongAutoDLEnsureSlot(xiaocongAutoDLGetSlot(t))
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "autodl": wake})
		return
	}

	targets, err := xiaocongAutoDLTargets()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": err.Error()})
		return
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	items := []gin.H{}
	var lastErr error
	for _, t := range targets {
		t := t
		wg.Add(1)
		go func() {
			defer wg.Done()
			wake, err := xiaocongAutoDLEnsureSlot(xiaocongAutoDLGetSlot(t))
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				lastErr = err
				return
			}
			items = append(items, wake)
		}()
	}
	wg.Wait()
	if lastErr != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": lastErr.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "autodl": xiaocongAutoDLStatusPayload(), "ensured": items})
}

func PostXiaocongAutoDLPowerOn(c *gin.Context) {
	id := xiaocongAutoDLEnsureRequest(c)
	t, ok := xiaocongAutoDLTargetByID(id)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "没有可用的 AutoDL 实例配置"})
		return
	}
	if err := xiaocongAutoDLPowerOnFor(t.Base, t.Token, t.ID); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": err.Error()})
		return
	}
	xiaocongAutoDLCancelIdlePowerOff(xiaocongAutoDLGetSlot(t))
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "开机指令已下发", "autodl": xiaocongAutoDLStatusPayload()})
}

func PostXiaocongAutoDLPowerOff(c *gin.Context) {
	id := xiaocongAutoDLEnsureRequest(c)
	t, ok := xiaocongAutoDLTargetByID(id)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "没有可用的 AutoDL 实例配置"})
		return
	}
	if err := xiaocongAutoDLPowerOffFor(t.Base, t.Token, t.ID); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": err.Error()})
		return
	}
	xiaocongAutoDLCancelIdlePowerOff(xiaocongAutoDLGetSlot(t))
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "关机指令已下发", "autodl": xiaocongAutoDLStatusPayload()})
}

func GetXiaocongAutoDLFallbackConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"success": true, "config": xiaocongAutoDLFallbackConfigPayload()})
}

func PostXiaocongAutoDLFallbackConfig(c *gin.Context) {
	var req struct {
		Enabled  *bool   `json:"enabled"`
		Max      *int    `json:"max"`
		GpuSpecs *string `json:"gpu_specs"`
		Regions  *string `json:"regions"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	values := map[string]string{}
	if req.Enabled != nil {
		values[xiaocongAutoDLFallbackEnabledOption] = strconv.FormatBool(*req.Enabled)
	}
	if req.Max != nil {
		n := *req.Max
		if n < 0 {
			n = 0
		}
		if n > 4 {
			n = 4
		}
		values[xiaocongAutoDLFallbackMaxOption] = strconv.Itoa(n)
	}
	if req.GpuSpecs != nil {
		values[xiaocongAutoDLFallbackSpecsOption] = strings.Join(splitNonEmpty(*req.GpuSpecs), ",")
	}
	if req.Regions != nil {
		values[xiaocongAutoDLFallbackRegionsOption] = strings.Join(splitNonEmpty(*req.Regions), ",")
	}
	if len(values) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "没有需要更新的配置"})
		return
	}
	if err := model.UpdateOptionsBulk(values); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "config": xiaocongAutoDLFallbackConfigPayload()})
}

func GetXiaocongAutoDLTokenConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"success": true, "config": xiaocongAutoDLTokenConfigPayload()})
}

func PostXiaocongAutoDLTokenConfig(c *gin.Context) {
	var req struct {
		Token string `json:"token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	if strings.TrimSpace(os.Getenv("XCY_AUTODL_ART_TOKEN")) != "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "已经通过环境变量 XCY_AUTODL_ART_TOKEN 配置，环境变量优先，后台修改不会生效"})
		return
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Token 不能为空"})
		return
	}
	if err := model.UpdateOption(xiaocongAutoDLTokenOption, token); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "config": xiaocongAutoDLTokenConfigPayload()})
}

func xiaocongAutoDLTokenConfigPayload() gin.H {
	envToken := strings.TrimSpace(os.Getenv("XCY_AUTODL_ART_TOKEN"))
	optionToken := xiaocongOption(xiaocongAutoDLTokenOption)
	token := envToken
	source := "option"
	if token != "" {
		source = "env"
	} else {
		token = optionToken
	}
	masked := ""
	if token != "" {
		if len(token) <= 8 {
			masked = strings.Repeat("*", len(token))
		} else {
			masked = token[:4] + "****" + token[len(token)-4:]
		}
	}
	return gin.H{
		"configured": token != "",
		"masked":     masked,
		"source":     source,
		"env_lock":   envToken != "",
	}
}

func GetXiaocongAutoDLInstancesConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"success": true, "config": xiaocongAutoDLInstancesConfigPayload()})
}

// PostXiaocongAutoDLDiscover 用当前 Token 拉取账号下所有实例，并补出 ComfyUI 地址。
// 只返回候选，不自动写配置，避免把不想调度的实例全部塞进池子。
func PostXiaocongAutoDLDiscover(c *gin.Context) {
	base, token, err := xiaocongAutoDLBaseToken()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	listURL := base + xiaocongAutoDLAPIPrefix + "/list"
	body, status, err := xiaocongAutoDLDo("POST", listURL, token, map[string]any{
		"page_index": 1,
		"page_size":  50,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": err.Error()})
		return
	}
	if status < 200 || status >= 300 {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": fmt.Sprintf("AutoDL 实例列表接口返回 %d", status)})
		return
	}
	data, _ := body["data"].(map[string]any)
	list, _ := data["list"].([]any)
	out := make([]gin.H, 0, len(list))
	for _, raw := range list {
		item, _ := raw.(map[string]any)
		id := strings.TrimSpace(fmt.Sprintf("%v", item["uuid"]))
		if id == "" || id == "<nil>" {
			continue
		}
		snapURL := base + xiaocongAutoDLAPIPrefix + "/snapshot?instance_uuid=" + url.QueryEscape(id)
		snap, _, snapErr := xiaocongAutoDLDo("GET", snapURL, token, nil)
		if snapErr != nil {
			continue
		}
		snapData, _ := snap["data"].(map[string]any)
		domain := strings.TrimSpace(fmt.Sprintf("%v", snapData["service_6006_domain"]))
		if domain == "" || domain == "<nil>" {
			continue
		}
		out = append(out, gin.H{
			"instance_id": id,
			"name":        item["name"],
			"status":      item["status"],
			"gpu_spec":    item["gpu_spec_uuid"],
			"comfy_url":   "https://" + strings.TrimRight(domain, "/"),
		})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "instances": out})
}

func PostXiaocongAutoDLInstancesConfig(c *gin.Context) {
	var req struct {
		Instances string `json:"instances"`
		URLs      string `json:"urls"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	ids := splitNonEmpty(req.Instances)
	urls := splitNonEmpty(req.URLs)
	if len(ids) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请至少填一个 AutoDL 实例 ID"})
		return
	}
	if len(urls) != len(ids) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": fmt.Sprintf("实例数和 ComfyUI 地址数不一致：%d 个实例，%d 个地址", len(ids), len(urls))})
		return
	}
	values := map[string]string{
		xiaocongAutoDLInstancesOption: strings.Join(ids, ","),
		xiaocongAutoDLComfyURLsOption: strings.Join(urls, ","),
	}
	if err := model.UpdateOptionsBulk(values); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "config": xiaocongAutoDLInstancesConfigPayload()})
}

func xiaocongAutoDLInstancesConfigPayload() gin.H {
	idsRaw := xiaocongAutoDLSetting("XCY_AUTODL_ART_INSTANCES", xiaocongAutoDLInstancesOption, "")
	if idsRaw == "" {
		idsRaw = xiaocongAutoDLSetting("XCY_AUTODL_ART_INSTANCE", "xiaocong.autodl_art_instance", "")
	}
	urlsRaw := xiaocongAutoDLSetting("XCY_LOCAL_COMFY_URLS", xiaocongAutoDLComfyURLsOption, "")
	if urlsRaw == "" {
		urlsRaw = xiaocongAutoDLSetting("XCY_LOCAL_COMFY_URL", "xiaocong.local_comfy_url", "")
	}
	ids := splitNonEmpty(idsRaw)
	urls := splitNonEmpty(urlsRaw)
	return gin.H{
		"instances":  ids,
		"urls":       urls,
		"configured": len(ids) > 0 && len(urls) == len(ids),
	}
}

func GetXiaocongAutoDLPowerOffConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"success": true, "config": xiaocongAutoDLPowerOffConfigPayload()})
}

func PostXiaocongAutoDLPowerOffConfig(c *gin.Context) {
	var req struct {
		Enabled  *bool `json:"enabled"`
		DelaySec *int  `json:"delay_sec"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	values := map[string]string{}
	if req.Enabled != nil {
		values[xiaocongAutoDLPowerOffEnabledOption] = strconv.FormatBool(*req.Enabled)
	}
	if req.DelaySec != nil {
		n := *req.DelaySec
		if n < 0 {
			n = 0
		}
		if n > 86400 {
			n = 86400
		}
		values[xiaocongAutoDLPowerOffDelayOption] = strconv.Itoa(n)
	}
	if len(values) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "没有需要更新的配置"})
		return
	}
	if err := model.UpdateOptionsBulk(values); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	if req.Enabled != nil && !*req.Enabled {
		xiaocongAutoDLCancelAllIdlePowerOff()
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "config": xiaocongAutoDLPowerOffConfigPayload()})
}
