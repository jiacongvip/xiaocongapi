package controller

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// AutoDL.Art ComfyUI 工作流网关：把「配音(IndexTTS2)」和「通用 ComfyUI 工作流」
// 包成小葱 API 的自定义接口，用普通 sk- 令牌鉴权。
//
// 配置来源（优先级从高到低）：
//   1. 环境变量 XCY_COMFY_BASE_URL / XCY_COMFY_TOKEN
//   2. 后台选项 xiaocong.comfy_base_url / xiaocong.comfy_token
// base 默认 https://www.autodl.art/api
const (
	xiaocongComfyDefaultBase     = "https://www.autodl.art/api"
	xiaocongComfyDefaultWorkflow = "indextts2-v1"
	xiaocongComfyPollInterval    = 5 * time.Second
	xiaocongComfyMaxWait         = 900 * time.Second
)

func xiaocongOption(key string) string {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return strings.TrimSpace(common.OptionMap[key])
}

func xiaocongComfySetting(envKey, optionKey, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
		return v
	}
	if v := xiaocongOption(optionKey); v != "" {
		return v
	}
	return fallback
}

func xiaocongComfyConfig() (base string, token string, err error) {
	base = strings.TrimRight(xiaocongComfySetting("XCY_COMFY_BASE_URL", "xiaocong.comfy_base_url", xiaocongComfyDefaultBase), "/")
	token = xiaocongComfySetting("XCY_COMFY_TOKEN", "xiaocong.comfy_token", "")
	if base == "" {
		return "", "", fmt.Errorf("ComfyUI 网关地址没配置（xiaocong.comfy_base_url）")
	}
	if token == "" {
		return "", "", fmt.Errorf("ComfyUI 令牌没配置（xiaocong.comfy_token），请在后台系统设置里填 ComfyUI 分组的令牌")
	}
	return base, token, nil
}

var xiaocongComfyClient = &http.Client{Timeout: 300 * time.Second}

func xiaocongComfyCall(method, url, token string, body any) (map[string]any, int, error) {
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
	req.Header.Set("Authorization", token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := xiaocongComfyClient.Do(req)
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
		return nil, resp.StatusCode, fmt.Errorf("ComfyUI 返回的不是 JSON（HTTP %d）: %s", resp.StatusCode, truncateForError(raw))
	}
	return data, resp.StatusCode, nil
}

func truncateForError(raw []byte) string {
	text := strings.TrimSpace(string(raw))
	if len(text) > 200 {
		return text[:200]
	}
	return text
}

func xiaocongComfySubmit(workflow string, payload any) (map[string]any, string, error) {
	base, token, err := xiaocongComfyConfig()
	if err != nil {
		return nil, "", err
	}
	workflow = strings.TrimSpace(workflow)
	if workflow == "" {
		workflow = xiaocongComfyDefaultWorkflow
	}
	url := fmt.Sprintf("%s/v1/comfyui/comfyui_workflow/%s", base, workflow)
	data, status, err := xiaocongComfyCall("POST", url, token, payload)
	if err != nil {
		return nil, "", err
	}
	code := strings.TrimSpace(fmt.Sprint(data["code"]))
	if status >= 400 || (code != "" && !strings.EqualFold(code, "Success")) {
		msg := strings.TrimSpace(fmt.Sprint(data["msg"]))
		if msg == "" {
			msg = fmt.Sprintf("ComfyUI 提交失败（HTTP %d）", status)
		}
		return nil, "", fmt.Errorf("%s", msg)
	}
	taskID := ""
	if d, ok := data["data"].(map[string]any); ok {
		taskID = strings.TrimSpace(fmt.Sprint(d["task_id"]))
	}
	if taskID == "" {
		return nil, "", fmt.Errorf("ComfyUI 没返回 task_id")
	}
	return data, taskID, nil
}

func xiaocongComfyResult(taskID string) (map[string]any, string, error) {
	base, token, err := xiaocongComfyConfig()
	if err != nil {
		return nil, "", err
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, "", fmt.Errorf("task_id 不能为空")
	}
	url := fmt.Sprintf("%s/v1/comfyui/comfyui_workflow/result/%s", base, taskID)
	data, status, err := xiaocongComfyCall("GET", url, token, nil)
	if err != nil {
		return nil, "", err
	}
	code := strings.TrimSpace(fmt.Sprint(data["code"]))
	if status >= 400 || (code != "" && !strings.EqualFold(code, "Success")) {
		msg := strings.TrimSpace(fmt.Sprint(data["msg"]))
		if msg == "" {
			msg = fmt.Sprintf("查询任务失败（HTTP %d）", status)
		}
		return nil, "", fmt.Errorf("%s", msg)
	}
	result, _ := data["data"].(map[string]any)
	state := strings.ToUpper(strings.TrimSpace(fmt.Sprint(result["status"])))
	return data, state, nil
}

// 从结果 JSON 里猜一个成品地址（音频/视频/图片）。
func xiaocongComfyOutputURL(node any) string {
	switch value := node.(type) {
	case map[string]any:
		for _, key := range []string{"url", "output_url", "audio_url", "video_url", "file_url", "result_url"} {
			if text, ok := value[key].(string); ok && strings.HasPrefix(text, "http") {
				return text
			}
		}
		for _, child := range value {
			if found := xiaocongComfyOutputURL(child); found != "" {
				return found
			}
		}
	case []any:
		for _, child := range value {
			if found := xiaocongComfyOutputURL(child); found != "" {
				return found
			}
		}
	case string:
		if strings.HasPrefix(value, "http") && (strings.Contains(value, ".wav") || strings.Contains(value, ".mp3") || strings.Contains(value, ".mp4") || strings.Contains(value, ".png") || strings.Contains(value, ".jpg")) {
			return value
		}
	}
	return ""
}

func xiaocongComfyWait(taskID string, timeout time.Duration) (map[string]any, string, string, error) {
	if timeout <= 0 {
		timeout = 300 * time.Second
	}
	if timeout > xiaocongComfyMaxWait {
		timeout = xiaocongComfyMaxWait
	}
	deadline := time.Now().Add(timeout)
	for {
		data, state, err := xiaocongComfyResult(taskID)
		if err != nil {
			return nil, "", "", err
		}
		if state == "SUCCESS" || state == "FAILED" || state == "ERROR" || state == "CANCELED" {
			result, _ := data["data"].(map[string]any)
			return data, state, xiaocongComfyOutputURL(result), nil
		}
		if time.Now().After(deadline) {
			return data, state, "", fmt.Errorf("等任务超时（%s），task_id=%s 仍在 %s", timeout, taskID, state)
		}
		time.Sleep(xiaocongComfyPollInterval)
	}
}

func xiaocongComfyRespond(c *gin.Context, data map[string]any, taskID, state, output string, billing map[string]any) {
	payload := gin.H{
		"success": true,
		"task_id": taskID,
		"status":  state,
		"output":  output,
		"result":  data,
	}
	if billing != nil {
		payload["billing"] = billing
	}
	c.JSON(http.StatusOK, payload)
}

// PostXiaocongIndexTTS 配音接口：文本 + 参考音频 -> IndexTTS2 克隆声音。
// POST /v1/xiaocong/digital-human/indextts
// body: {text, ref_audio|prompt_simple, emo_ref_audio?, emo_control_method?, emo_*, wait?, timeout_sec?, workflow?}
func PostXiaocongIndexTTS(c *gin.Context) {
	var request struct {
		Text             string   `json:"text"`
		Prompt           string   `json:"prompt_text"`
		RefAudio         string   `json:"ref_audio"`
		PromptSimple     string   `json:"prompt_simple"`
		EmoRefAudio      string   `json:"emo_ref_audio"`
		EmoControlMethod string   `json:"emo_control_method"`
		EmoCalm          *float64 `json:"emo_calm"`
		EmoHappy         *float64 `json:"emo_happy"`
		EmoSad           *float64 `json:"emo_sad"`
		EmoAngry         *float64 `json:"emo_angry"`
		EmoAfraid        *float64 `json:"emo_afraid"`
		EmoDisgusted     *float64 `json:"emo_disgusted"`
		EmoMelancholic   *float64 `json:"emo_melancholic"`
		EmoSurprised     *float64 `json:"emo_surprised"`
		EmoRandom        *bool    `json:"emo_random"`
		Wait             bool     `json:"wait"`
		TimeoutSec       int      `json:"timeout_sec"`
		Workflow         string   `json:"workflow"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorMsg(c, "请求体不是合法 JSON："+err.Error())
		return
	}
	text := strings.TrimSpace(request.Text)
	if text == "" {
		text = strings.TrimSpace(request.Prompt)
	}
	if text == "" {
		common.ApiErrorMsg(c, "text 不能为空")
		return
	}
	ref := strings.TrimSpace(request.PromptSimple)
	if ref == "" {
		ref = strings.TrimSpace(request.RefAudio)
	}
	if ref == "" {
		common.ApiErrorMsg(c, "ref_audio 不能为空：给一段参考音频的 URL 或 data:audio/wav;base64,...")
		return
	}
	// 裸 base64 自动补 data URL 头，避免上游把 wav 标成 audio/wave 拒收。
	if !strings.HasPrefix(ref, "http") && !strings.HasPrefix(ref, "data:") {
		ref = "data:audio/wav;base64," + ref
	}
	payload := map[string]any{
		"prompt_text":   text,
		"prompt_simple": ref,
	}
	if method := strings.TrimSpace(request.EmoControlMethod); method != "" {
		payload["emo_control_method"] = method
	} else {
		payload["emo_control_method"] = "与音色参考音频相同"
	}
	if strings.TrimSpace(request.EmoRefAudio) != "" {
		payload["emo_ref_audio"] = strings.TrimSpace(request.EmoRefAudio)
	}
	emo := map[string]*float64{
		"emo_calm":        request.EmoCalm,
		"emo_happy":       request.EmoHappy,
		"emo_sad":         request.EmoSad,
		"emo_angry":       request.EmoAngry,
		"emo_afraid":      request.EmoAfraid,
		"emo_disgusted":   request.EmoDisgusted,
		"emo_melancholic": request.EmoMelancholic,
		"emo_surprised":   request.EmoSurprised,
	}
	for _, key := range []string{"emo_calm", "emo_happy", "emo_sad", "emo_angry", "emo_afraid", "emo_disgusted", "emo_melancholic", "emo_surprised"} {
		if value := emo[key]; value != nil {
			payload[key] = *value
		}
	}
	if request.EmoRandom != nil {
		payload["emo_random"] = *request.EmoRandom
	}
	if _, ok := payload["emo_calm"]; !ok {
		payload["emo_calm"] = 0.3
	}
	if _, ok := payload["emo_happy"]; !ok {
		payload["emo_happy"] = 0.5
	}
	if _, ok := payload["emo_random"]; !ok {
		payload["emo_random"] = false
	}
	workflow := strings.TrimSpace(request.Workflow)
	if workflow == "" {
		workflow = xiaocongComfyDefaultWorkflow
	}
	data, taskID, err := xiaocongComfySubmit(workflow, payload)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	state := "QUEUED"
	if d, ok := data["data"].(map[string]any); ok {
		state = strings.ToUpper(strings.TrimSpace(fmt.Sprint(d["status"])))
	}
	xiaocongRegisterTask(c, taskID, "tts", "xdh-index-tts")
	if !request.Wait {
		xiaocongComfyRespond(c, data, taskID, state, "", nil)
		return
	}
	timeout := time.Duration(request.TimeoutSec) * time.Second
	final, finalState, output, err := xiaocongComfyWait(taskID, timeout)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	billing := map[string]any(nil)
	if finalState == "SUCCESS" {
		billing = xiaocongBillTask(c, taskID, "tts", "xdh-index-tts", output)
	}
	xiaocongComfyRespond(c, final, taskID, finalState, output, billing)
}

// PostXiaocongComfyRun 通用 ComfyUI 工作流：body 里的 params 原样转给上游工作流。
// POST /v1/xiaocong/digital-human/comfyui/run
// body: {workflow, params:{...}, wait?, timeout_sec?}
func PostXiaocongComfyRun(c *gin.Context) {
	var request struct {
		Workflow   string         `json:"workflow"`
		Params     map[string]any `json:"params"`
		Wait       bool           `json:"wait"`
		TimeoutSec int            `json:"timeout_sec"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorMsg(c, "请求体不是合法 JSON："+err.Error())
		return
	}
	workflow := strings.TrimSpace(request.Workflow)
	if workflow == "" {
		common.ApiErrorMsg(c, "workflow 不能为空：比如 \"indextts2-v1\" 或 \"H3图生视频-音频同步(自动对口型)\"")
		return
	}
	if len(request.Params) == 0 {
		common.ApiErrorMsg(c, "params 不能为空：按上游工作流的入参传")
		return
	}
	data, taskID, err := xiaocongComfySubmit(workflow, request.Params)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	state := "QUEUED"
	if d, ok := data["data"].(map[string]any); ok {
		state = strings.ToUpper(strings.TrimSpace(fmt.Sprint(d["status"])))
	}
	xiaocongRegisterTask(c, taskID, "comfy", workflow)
	if !request.Wait {
		xiaocongComfyRespond(c, data, taskID, state, "", nil)
		return
	}
	timeout := time.Duration(request.TimeoutSec) * time.Second
	final, finalState, output, err := xiaocongComfyWait(taskID, timeout)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	billing := map[string]any(nil)
	if finalState == "SUCCESS" {
		billing = xiaocongBillTask(c, taskID, "comfy", workflow, output)
	}
	xiaocongComfyRespond(c, final, taskID, finalState, output, billing)
}

// GetXiaocongComfyResult 查询任务：GET /v1/xiaocong/digital-human/comfyui/result?task_id=xxx
func GetXiaocongComfyResult(c *gin.Context) {
	taskID := strings.TrimSpace(c.Query("task_id"))
	if taskID == "" {
		taskID = strings.TrimSpace(c.Query("id"))
	}
	if taskID == "" {
		common.ApiErrorMsg(c, "task_id 不能为空")
		return
	}
	data, state, err := xiaocongComfyResult(taskID)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	result, _ := data["data"].(map[string]any)
	output := xiaocongComfyOutputURL(result)
	billing := map[string]any(nil)
	if state == "SUCCESS" {
		billing = xiaocongBillTask(c, taskID, "", "", output)
	}
	xiaocongComfyRespond(c, data, taskID, state, output, billing)
}

// ---------- 按秒计费 ----------

const (
	xiaocongTTSPerSecondDefault   = 100  // 额度/秒（配音）
	xiaocongComfyPerSecondDefault = 4000 // 额度/秒（视频等 ComfyUI 工作流）
	xiaocongMediaMaxBytes         = 200 << 20
)

var xiaocongChargeTableOnce sync.Once

func xiaocongEnsureChargeTable() {
	xiaocongChargeTableOnce.Do(func() {
		if model.DB == nil {
			return
		}
		if err := model.DB.Exec(`CREATE TABLE IF NOT EXISTS xiaocong_task_charges (
			task_id text PRIMARY KEY,
			user_id bigint NOT NULL DEFAULT 0,
			token_id bigint NOT NULL DEFAULT 0,
			kind text NOT NULL DEFAULT '',
			model_name text NOT NULL DEFAULT '',
			seconds double precision NOT NULL DEFAULT 0,
			quota bigint NOT NULL DEFAULT 0,
			charged boolean NOT NULL DEFAULT false,
			created_at timestamptz NOT NULL DEFAULT now()
		)`).Error; err != nil {
			common.SysError(common.LogText("create xiaocong_task_charges failed: %s", err.Error()))
		}
	})
}

func xiaocongPerSecond(kind string) int {
	key := "xiaocong.tts_quota_per_second"
	def := xiaocongTTSPerSecondDefault
	if kind != "tts" {
		key = "xiaocong.comfy_quota_per_second"
		def = xiaocongComfyPerSecondDefault
	}
	raw := xiaocongOption(key)
	if raw == "" {
		return def
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return def
	}
	return value
}

func xiaocongRegisterTask(c *gin.Context, taskID, kind, modelName string) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return
	}
	xiaocongEnsureChargeTable()
	if model.DB == nil {
		return
	}
	err := model.DB.Exec(`INSERT INTO xiaocong_task_charges(task_id,user_id,token_id,kind,model_name)
		VALUES (?,?,?,?,?) ON CONFLICT (task_id) DO NOTHING`,
		taskID, c.GetInt("id"), c.GetInt("token_id"), kind, modelName).Error
	if err != nil {
		common.SysError(common.LogText("register charge task %s failed: %s", taskID, err.Error()))
	}
}

type xiaocongChargeRow struct {
	TaskID    string  `gorm:"column:task_id"`
	UserID    int     `gorm:"column:user_id"`
	TokenID   int     `gorm:"column:token_id"`
	Kind      string  `gorm:"column:kind"`
	ModelName string  `gorm:"column:model_name"`
	Seconds   float64 `gorm:"column:seconds"`
	Quota     int64   `gorm:"column:quota"`
	Charged   bool    `gorm:"column:charged"`
}

func xiaocongWavSeconds(raw []byte) (float64, bool) {
	if len(raw) < 12 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return 0, false
	}
	byteRate := 0
	dataSize := 0
	for offset := 12; offset+8 <= len(raw); {
		id := string(raw[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(raw[offset+4 : offset+8]))
		body := offset + 8
		if id == "fmt " && body+12 <= len(raw) {
			byteRate = int(binary.LittleEndian.Uint32(raw[body+8 : body+12]))
		}
		if id == "data" {
			dataSize = size
			if body+dataSize > len(raw) {
				dataSize = len(raw) - body
			}
			break
		}
		if size <= 0 || body+size > len(raw) {
			break
		}
		offset = body + size
		if size%2 == 1 {
			offset++
		}
	}
	if byteRate <= 0 || dataSize <= 0 {
		return 0, false
	}
	return float64(dataSize) / float64(byteRate), true
}

func xiaocongFindMvhd(raw []byte, start, end int) (float64, bool) {
	for offset := start; offset+8 <= end; {
		size := int(binary.BigEndian.Uint32(raw[offset : offset+4]))
		kind := string(raw[offset+4 : offset+8])
		header := 8
		if size == 1 && offset+16 <= end {
			size = int(binary.BigEndian.Uint64(raw[offset+8 : offset+16]))
			header = 16
		}
		if size <= 0 {
			size = end - offset
		}
		if offset+size > end || size < header {
			return 0, false
		}
		if kind == "mvhd" {
			body := offset + header
			if body+4 > end {
				return 0, false
			}
			version := raw[body]
			if version == 0 && body+20 <= end {
				timescale := binary.BigEndian.Uint32(raw[body+12 : body+16])
				duration := binary.BigEndian.Uint32(raw[body+16 : body+20])
				if timescale == 0 {
					return 0, false
				}
				return float64(duration) / float64(timescale), true
			}
			if version == 1 && body+32 <= end {
				timescale := binary.BigEndian.Uint32(raw[body+20 : body+24])
				duration := binary.BigEndian.Uint64(raw[body+24 : body+32])
				if timescale == 0 {
					return 0, false
				}
				return float64(duration) / float64(timescale), true
			}
			return 0, false
		}
		if kind == "moov" || kind == "trak" || kind == "mdia" {
			if seconds, ok := xiaocongFindMvhd(raw, offset+header, offset+size); ok {
				return seconds, true
			}
		}
		offset += size
	}
	return 0, false
}

func xiaocongMp4Seconds(raw []byte) (float64, bool) {
	if len(raw) < 16 || string(raw[4:8]) != "ftyp" {
		return 0, false
	}
	return xiaocongFindMvhd(raw, 0, len(raw))
}

func xiaocongMediaSeconds(url string) (float64, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return 0, fmt.Errorf("没有成品地址，量不出时长")
	}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0, err
	}
	resp, err := (&http.Client{Timeout: 120 * time.Second}).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("下载成品失败（HTTP %d）", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, xiaocongMediaMaxBytes))
	if err != nil {
		return 0, err
	}
	if seconds, ok := xiaocongWavSeconds(raw); ok && seconds > 0 {
		return seconds, nil
	}
	if seconds, ok := xiaocongMp4Seconds(raw); ok && seconds > 0 {
		return seconds, nil
	}
	return 0, fmt.Errorf("认不出音频/视频时长（文件 %d 字节）", len(raw))
}

// xiaocongBillTask 在任务成功后按秒数扣额度。同一个 task_id 只扣一次。
func xiaocongBillTask(c *gin.Context, taskID, kindFallback, modelFallback, output string) map[string]any {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil
	}
	xiaocongEnsureChargeTable()
	row := xiaocongChargeRow{}
	if model.DB != nil {
		model.DB.Raw(`SELECT task_id,user_id,token_id,kind,model_name,seconds,quota,charged
			FROM xiaocong_task_charges WHERE task_id = ?`, taskID).Scan(&row)
	}
	if row.TaskID == "" {
		if output == "" {
			return nil
		}
		xiaocongRegisterTask(c, taskID, kindFallback, modelFallback)
		model.DB.Raw(`SELECT task_id,user_id,token_id,kind,model_name,seconds,quota,charged
			FROM xiaocong_task_charges WHERE task_id = ?`, taskID).Scan(&row)
		if row.TaskID == "" {
			return map[string]any{"charged": false, "reason": "没有计费记录"}
		}
	}
	if row.Charged {
		return map[string]any{"charged": true, "already": true, "seconds": row.Seconds, "quota": row.Quota}
	}
	kind := row.Kind
	if kind == "" {
		kind = kindFallback
	}
	modelName := row.ModelName
	if modelName == "" {
		modelName = modelFallback
	}
	seconds, err := xiaocongMediaSeconds(output)
	if err != nil {
		return map[string]any{"charged": false, "reason": err.Error()}
	}
	rate := xiaocongPerSecond(kind)
	quota := int(math.Ceil(seconds * float64(rate)))
	if quota <= 0 {
		return map[string]any{"charged": false, "seconds": seconds, "reason": "单价为 0，未扣费"}
	}
	token, tokenErr := model.GetTokenById(row.TokenID)
	if tokenErr != nil || token == nil {
		return map[string]any{"charged": false, "seconds": seconds, "reason": "令牌不存在，未扣费"}
	}
	if !token.UnlimitedQuota {
		if err := model.DecreaseTokenQuota(row.TokenID, token.Key, quota); err != nil {
			return map[string]any{"charged": false, "seconds": seconds, "reason": "扣令牌额度失败：" + err.Error()}
		}
	}
	if err := model.DecreaseUserQuota(row.UserID, quota, true); err != nil {
		return map[string]any{"charged": false, "seconds": seconds, "reason": "扣用户额度失败：" + err.Error()}
	}
	model.UpdateUserUsedQuotaAndRequestCount(row.UserID, quota)
	model.RecordConsumeLog(c, row.UserID, model.RecordConsumeLogParams{
		ModelName: modelName,
		TokenName: token.Name,
		TokenId:   row.TokenID,
		Quota:     quota,
	})
	if model.DB != nil {
		model.DB.Exec(`UPDATE xiaocong_task_charges SET seconds = ?, quota = ?, charged = true WHERE task_id = ?`,
			seconds, quota, taskID)
	}
	return map[string]any{
		"charged":    true,
		"seconds":    math.Round(seconds*10) / 10,
		"quota":      quota,
		"rate":       rate,
		"model_name": modelName,
	}
}
