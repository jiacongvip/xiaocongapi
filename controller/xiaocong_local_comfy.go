package controller

// 自有 AutoDL / 本机 ComfyUI（标准 /prompt + /history 协议）的封装。
//
// 与托管版 AutoDL.Art 网关不同：这里直接提交 API 格式的工作流 JSON，
// 由服务端把 LoadImage / LoadAudio 换成本次请求传进来的图和音频。
//
// 配置：环境变量 XCY_LOCAL_COMFY_URL 优先，其次 options 表
// xiaocong.local_comfy_url。该地址是本机/实例的 ComfyUI 根地址，
// 例如 https://u1285975-794906b41b83.bjb2.seetacloud.com:8443

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

const (
	xiaocongLocalComfyPoll = 5 * time.Second
	xiaocongLocalComfyWait = 1800 * time.Second
)

type xiaocongLocalComfyRequest struct {
	Preset         string         `json:"preset"`
	Workflow       map[string]any `json:"workflow"`
	ImageURL       string         `json:"image_url"`
	ImageBase64    string         `json:"image_base64"`
	AudioURL       string         `json:"audio_url"`
	AudioBase64    string         `json:"audio_base64"`
	Prompt         string         `json:"prompt"`
	FilenamePrefix string         `json:"filename_prefix"`
	Wait           *bool          `json:"wait"`
	TimeoutSec     int            `json:"timeout_sec"`
}

type xiaocongLocalComfyFile struct {
	Filename  string `json:"filename"`
	Subfolder string `json:"subfolder"`
	Type      string `json:"type"`
	URL       string `json:"url"`
	IsVideo   bool   `json:"is_video"`
}

func xiaocongLocalComfyBase() string {
	base := strings.TrimSpace(xiaocongComfySetting("XCY_LOCAL_COMFY_URL", "xiaocong.local_comfy_url", ""))
	return strings.TrimRight(base, "/")
}

var xiaocongLocalComfyClient = &http.Client{Timeout: 300 * time.Second}

func xiaocongLocalComfyJSON(method, fullURL string, body any) (map[string]any, int, error) {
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
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := xiaocongLocalComfyClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("ComfyUI 返回的不是 JSON（HTTP %d）: %s", resp.StatusCode, truncateForError(raw))
	}
	return data, resp.StatusCode, nil
}

func xiaocongDecodeMedia(urlValue, b64Value, defaultExt string) ([]byte, string, error) {
	if strings.TrimSpace(b64Value) != "" {
		raw := strings.TrimSpace(b64Value)
		if idx := strings.Index(raw, ","); strings.Contains(raw[:minInt(idx+1, len(raw))], "base64") {
			raw = raw[idx+1:]
		}
		data, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return nil, "", fmt.Errorf("base64 解码失败: %w", err)
		}
		return data, defaultExt, nil
	}
	urlValue = strings.TrimSpace(urlValue)
	if urlValue == "" {
		return nil, "", fmt.Errorf("没有传图片或音频")
	}
	req, err := http.NewRequest("GET", urlValue, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := xiaocongLocalComfyClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("下载素材失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("下载素材失败（HTTP %d）", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 200<<20))
	if err != nil {
		return nil, "", err
	}
	ext := defaultExt
	if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "png") {
		ext = ".png"
	} else if strings.Contains(ct, "jpeg") || strings.Contains(ct, "jpg") {
		ext = ".jpg"
	} else if strings.Contains(ct, "mpeg") || strings.Contains(ct, "mp3") {
		ext = ".mp3"
	}
	if u, err := url.Parse(urlValue); err == nil {
		for _, e := range []string{".png", ".jpg", ".jpeg", ".webp", ".wav", ".mp3", ".m4a"} {
			if strings.HasSuffix(strings.ToLower(u.Path), e) {
				ext = e
			}
		}
	}
	return data, ext, nil
}

func xiaocongUploadToComfy(base, filename string, data []byte) (string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("image", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	_ = writer.WriteField("type", "input")
	_ = writer.WriteField("overwrite", "true")
	if err := writer.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequest("POST", base+"/upload/image", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := xiaocongLocalComfyClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("上传素材到 ComfyUI 失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("上传素材到 ComfyUI 失败（HTTP %d）: %s", resp.StatusCode, truncateForError(raw))
	}
	var data2 map[string]any
	if err := json.Unmarshal(raw, &data2); err != nil {
		return "", fmt.Errorf("上传返回异常: %s", truncateForError(raw))
	}
	name := strings.TrimSpace(fmt.Sprint(data2["name"]))
	if name == "" {
		return "", fmt.Errorf("上传后没拿到文件名: %s", truncateForError(raw))
	}
	return name, nil
}

func xiaocongLocalComfyWorkflow(req *xiaocongLocalComfyRequest) (map[string]any, error) {
	if len(req.Workflow) > 0 {
		return req.Workflow, nil
	}
	switch strings.ToLower(strings.TrimSpace(req.Preset)) {
	case "", "sanqi", "sanqi_koubo", "三七", "三七口播":
		var wf map[string]any
		if err := json.Unmarshal(xiaocongSanqiWorkflowJSON, &wf); err != nil {
			return nil, fmt.Errorf("内置三七工作流解析失败: %w", err)
		}
		return wf, nil
	default:
		return nil, fmt.Errorf("未知 preset: %s", req.Preset)
	}
}

func xiaocongPatchLocalWorkflow(wf map[string]any, imageName, audioName, prompt, prefix string) int {
	patched := 0
	for _, raw := range wf {
		node, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		classType, _ := node["class_type"].(string)
		inputs, _ := node["inputs"].(map[string]any)
		if inputs == nil {
			continue
		}
		switch classType {
		case "LoadImage":
			inputs["image"] = imageName
			patched++
		case "LoadAudio":
			inputs["audio"] = audioName
			patched++
		case "WanVideoTextEncode":
			if strings.TrimSpace(prompt) != "" {
				inputs["positive_prompt"] = prompt
			}
		case "SaveVideo", "VHS_VideoCombine":
			if strings.TrimSpace(prefix) != "" {
				inputs["filename_prefix"] = prefix
			}
		}
	}
	return patched
}

func xiaocongLocalComfySubmit(base string, wf map[string]any) (string, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return "", fmt.Errorf("自有 ComfyUI 地址没配置（xiaocong.local_comfy_url）")
	}
	clientID := fmt.Sprintf("xiaocong-%d", time.Now().UnixNano())
	data, status, err := xiaocongLocalComfyJSON("POST", base+"/prompt", map[string]any{
		"prompt":    wf,
		"client_id": clientID,
	})
	if err != nil {
		return "", err
	}
	if status >= 400 {
		if raw, ok := data["node_errors"]; ok {
			return "", fmt.Errorf("ComfyUI 参数校验失败: %v", raw)
		}
		return "", fmt.Errorf("ComfyUI 提交失败（HTTP %d）", status)
	}
	promptID := strings.TrimSpace(fmt.Sprint(data["prompt_id"]))
	if promptID == "" {
		return "", fmt.Errorf("ComfyUI 没返回 prompt_id")
	}
	return promptID, nil
}

func xiaocongLocalComfyHistory(base, promptID string) (map[string]any, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return nil, fmt.Errorf("自有 ComfyUI 地址没配置（xiaocong.local_comfy_url）")
	}
	data, status, err := xiaocongLocalComfyJSON("GET", base+"/history/"+url.PathEscape(promptID), nil)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("查询 ComfyUI 任务失败（HTTP %d）", status)
	}
	if entry, ok := data[promptID].(map[string]any); ok {
		return entry, nil
	}
	return nil, nil
}

func xiaocongLocalComfyFiles(base string, entry map[string]any) []xiaocongLocalComfyFile {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	out := []xiaocongLocalComfyFile{}
	outputs, _ := entry["outputs"].(map[string]any)
	for _, raw := range outputs {
		node, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		for _, key := range []string{"gifs", "videos", "images", "audio"} {
			arr, _ := node[key].([]any)
			for _, item := range arr {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				filename := strings.TrimSpace(fmt.Sprint(m["filename"]))
				if filename == "" {
					continue
				}
				subfolder := strings.TrimSpace(fmt.Sprint(m["subfolder"]))
				kind := strings.TrimSpace(fmt.Sprint(m["type"]))
				if kind == "" {
					kind = "output"
				}
				format := strings.ToLower(strings.TrimSpace(fmt.Sprint(m["format"])))
				lower := strings.ToLower(filename)
				isVideo := strings.Contains(format, "video") || strings.HasSuffix(lower, ".mp4") || strings.HasSuffix(lower, ".webm") || strings.HasSuffix(lower, ".mov")
				q := url.Values{}
				q.Set("filename", filename)
				q.Set("subfolder", subfolder)
				q.Set("type", kind)
				out = append(out, xiaocongLocalComfyFile{
					Filename:  filename,
					Subfolder: subfolder,
					Type:      kind,
					URL:       base + "/view?" + q.Encode(),
					IsVideo:   isVideo,
				})
			}
		}
	}
	return out
}

func xiaocongLocalComfyResponse(base, promptID string, entry map[string]any, elapsed time.Duration) gin.H {
	files := xiaocongLocalComfyFiles(base, entry)
	output := ""
	for _, f := range files {
		if f.IsVideo {
			output = f.URL
			break
		}
	}
	if output == "" && len(files) > 0 {
		output = files[0].URL
	}
	status := "RUNNING"
	if entry != nil {
		if st, ok := entry["status"].(map[string]any); ok {
			if str := strings.TrimSpace(fmt.Sprint(st["status_str"])); str != "" {
				status = strings.ToUpper(str)
			}
			if done, _ := st["completed"].(bool); done && status == "RUNNING" {
				status = "SUCCESS"
			}
		}
	}
	return gin.H{
		"success":     status == "SUCCESS",
		"prompt_id":   promptID,
		"status":      status,
		"output":      output,
		"files":       files,
		"billing":     gin.H{"local": true, "charged": false},
		"elapsed_sec": int(elapsed.Seconds()),
	}
}

// PostXiaocongLocalComfyRun 提交一条自有 ComfyUI 工作流。
func PostXiaocongLocalComfyRun(c *gin.Context) {
	var req xiaocongLocalComfyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}

	slot, wake, err := xiaocongAutoDLAcquire(c.Request.Context())
	base := ""
	instanceID := ""
	release := false
	if err != nil {
		if !errors.Is(err, errAutoDLNotConfigured) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "AutoDL 调度失败: " + err.Error()})
			return
		}
		// 没有 AutoDL 配置时，保留旧的单 ComfyUI 用法。
		base = xiaocongLocalComfyBase()
		wake = gin.H{"configured": false, "action": "none"}
		if base == "" {
			c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "自有 ComfyUI 地址没配置（xiaocong.local_comfy_url）"})
			return
		}
	} else {
		base = slot.Target.ComfyURL
		instanceID = slot.Target.ID
		release = true
		defer func() {
			if release {
				xiaocongAutoDLReleaseSlotIdle(slot)
			}
		}()
	}
	wf, err := xiaocongLocalComfyWorkflow(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	imageData, imageExt, err := xiaocongDecodeMedia(req.ImageURL, req.ImageBase64, ".png")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "图片: " + err.Error()})
		return
	}
	audioData, audioExt, err := xiaocongDecodeMedia(req.AudioURL, req.AudioBase64, ".wav")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "音频: " + err.Error()})
		return
	}
	imageName, err := xiaocongUploadToComfy(base, "xcy-image"+imageExt, imageData)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": err.Error()})
		return
	}
	audioName, err := xiaocongUploadToComfy(base, "xcy-audio"+audioExt, audioData)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": err.Error()})
		return
	}
	started := time.Now()
	patched := xiaocongPatchLocalWorkflow(wf, imageName, audioName, req.Prompt, req.FilenamePrefix)
	if patched < 2 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": fmt.Sprintf("工作流里只找到 %d 个可替换的 LoadImage/LoadAudio 节点", patched)})
		return
	}
	promptID, err := xiaocongLocalComfySubmit(base, wf)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": err.Error()})
		return
	}
	xiaocongLocalComfyRememberTask(promptID, base, instanceID)
	wait := true
	if req.Wait != nil {
		wait = *req.Wait
	}
	if !wait {
		if slot != nil {
			release = false
			go xiaocongLocalComfyWatchAndRelease(slot, base, promptID)
		}
		c.JSON(http.StatusOK, gin.H{
			"success":     true,
			"prompt_id":   promptID,
			"status":      "QUEUED",
			"billing":     gin.H{"local": true, "charged": false},
			"image_name":  imageName,
			"audio_name":  audioName,
			"instance_id": instanceID,
			"autodl":      wake,
		})
		return
	}
	timeout := time.Duration(req.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = xiaocongLocalComfyWait
	}
	deadline := time.Now().Add(timeout)
	for {
		entry, err := xiaocongLocalComfyHistory(base, promptID)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"success": false, "prompt_id": promptID, "message": err.Error()})
			return
		}
		if entry != nil {
			if st, ok := entry["status"].(map[string]any); ok {
				done, _ := st["completed"].(bool)
				statusStr := strings.ToLower(strings.TrimSpace(fmt.Sprint(st["status_str"])))
				if done || statusStr == "success" || statusStr == "error" {
					resp := xiaocongLocalComfyResponse(base, promptID, entry, time.Since(started))
					resp["autodl"] = wake
					resp["instance_id"] = instanceID
					if statusStr == "error" {
						resp["success"] = false
						resp["message"] = "ComfyUI 执行失败"
					}
					c.JSON(http.StatusOK, resp)
					return
				}
			}
		}
		if time.Now().After(deadline) {
			c.JSON(http.StatusGatewayTimeout, gin.H{
				"success":   false,
				"prompt_id": promptID,
				"status":    "TIMEOUT",
				"message":   fmt.Sprintf("等待超过 %d 秒", int(timeout.Seconds())),
			})
			return
		}
		time.Sleep(xiaocongLocalComfyPoll)
	}
}

// GetXiaocongLocalComfyResult 查询自有 ComfyUI 任务。
func GetXiaocongLocalComfyResult(c *gin.Context) {
	promptID := strings.TrimSpace(c.Query("prompt_id"))
	if promptID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "缺少 prompt_id"})
		return
	}
	base, instanceID := xiaocongLocalComfyTaskBase(promptID)
	if base == "" {
		base = xiaocongLocalComfyBase()
	}
	if base == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "自有 ComfyUI 地址没配置"})
		return
	}
	entry, err := xiaocongLocalComfyHistory(base, promptID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": err.Error()})
		return
	}
	if entry == nil {
		c.JSON(http.StatusOK, gin.H{
			"success":     true,
			"prompt_id":   promptID,
			"status":      "RUNNING",
			"billing":     gin.H{"local": true, "charged": false},
			"instance_id": instanceID,
		})
		return
	}
	resp := xiaocongLocalComfyResponse(base, promptID, entry, 0)
	if instanceID != "" {
		resp["instance_id"] = instanceID
	}
	c.JSON(http.StatusOK, resp)
}

type xiaocongLocalComfyTaskInfo struct {
	Base       string
	InstanceID string
	At         time.Time
}

var (
	xiaocongLocalComfyTaskMu sync.Mutex
	xiaocongLocalComfyTasks  = map[string]xiaocongLocalComfyTaskInfo{}
)

func xiaocongLocalComfyRememberTask(promptID, base, instanceID string) {
	xiaocongLocalComfyTaskMu.Lock()
	defer xiaocongLocalComfyTaskMu.Unlock()
	now := time.Now()
	for id, info := range xiaocongLocalComfyTasks {
		if now.Sub(info.At) > 2*time.Hour {
			delete(xiaocongLocalComfyTasks, id)
		}
	}
	xiaocongLocalComfyTasks[promptID] = xiaocongLocalComfyTaskInfo{Base: base, InstanceID: instanceID, At: now}
}

func xiaocongLocalComfyTaskBase(promptID string) (string, string) {
	xiaocongLocalComfyTaskMu.Lock()
	defer xiaocongLocalComfyTaskMu.Unlock()
	info, ok := xiaocongLocalComfyTasks[promptID]
	if !ok {
		return "", ""
	}
	return info.Base, info.InstanceID
}

// xiaocongLocalComfyWatchAndRelease 异步任务不阻塞 HTTP，但槽位要占到这里真正结束。
func xiaocongLocalComfyWatchAndRelease(slot *xiaocongAutoDLSlot, base, promptID string) {
	defer xiaocongAutoDLReleaseSlotIdle(slot)
	deadline := time.Now().Add(xiaocongLocalComfyWait)
	for {
		entry, err := xiaocongLocalComfyHistory(base, promptID)
		if err != nil || entry != nil {
			if entry != nil {
				if st, ok := entry["status"].(map[string]any); ok {
					done, _ := st["completed"].(bool)
					statusStr := strings.ToLower(strings.TrimSpace(fmt.Sprint(st["status_str"])))
					if done || statusStr == "success" || statusStr == "error" {
						return
					}
				}
			} else if err != nil {
				// 查询出错时继续重试，避免网络抖动导致槽位提前释放。
			}
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(xiaocongLocalComfyPoll)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
