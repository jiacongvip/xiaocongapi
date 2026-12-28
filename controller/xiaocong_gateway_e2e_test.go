package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type gatewayE2ECapture struct {
	mu     sync.Mutex
	hits   int
	bodies []map[string]any
	auth   string
}

func (c *gatewayE2ECapture) record(r *http.Request) {
	var body map[string]any
	raw, _ := readAllBody(r)
	_ = common.Unmarshal(raw, &body)
	c.mu.Lock()
	c.hits++
	c.bodies = append(c.bodies, body)
	c.auth = r.Header.Get("Authorization")
	c.mu.Unlock()
}

func (c *gatewayE2ECapture) snapshot() (int, string, map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var last map[string]any
	if len(c.bodies) > 0 {
		last = c.bodies[len(c.bodies)-1]
	}
	return c.hits, c.auth, last
}

func readAllBody(r *http.Request) ([]byte, error) {
	buf := new(bytes.Buffer)
	_, err := buf.ReadFrom(r.Body)
	return buf.Bytes(), err
}

func setupGatewayE2E(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	dsn := fmt.Sprintf("file:%s_e2e?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	// AutoMigrate twice to cover migration idempotency.
	require.NoError(t, db.AutoMigrate(&model.XiaocongGatewayTask{}, &model.Option{}))
	require.NoError(t, db.AutoMigrate(&model.XiaocongGatewayTask{}, &model.Option{}))

	prevDB := model.DB
	model.DB = db
	common.OptionMapRWMutex.Lock()
	prevOptions := common.OptionMap
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		model.DB = prevDB
		common.OptionMapRWMutex.Lock()
		common.OptionMap = prevOptions
		common.OptionMapRWMutex.Unlock()
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("id", 7)
		c.Set("token_id", 9)
		c.Next()
	})
	r.POST("/v1/xiaocong/gateway/task", SubmitXiaocongGatewayTask)
	r.GET("/v1/xiaocong/gateway/task/:id", GetXiaocongGatewayTask)
	r.GET("/api/xiaocong/gateway/config", GetXiaocongGatewayConfig)
	r.PUT("/api/xiaocong/gateway/config", UpdateXiaocongGatewayConfig)
	r.POST("/api/xiaocong/gateway/test-run", TestRunXiaocongGateway)
	r.GET("/api/xiaocong/gateway/tasks", ListXiaocongGatewayTasks)
	r.GET("/api/xiaocong/gateway/tasks/:id", GetXiaocongGatewayTaskDetail)
	r.POST("/api/xiaocong/gateway/tasks/:id/retry", RetryXiaocongGatewayTask)
	return r
}

func gatewayE2ERequest(t *testing.T, r *gin.Engine, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := common.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var decoded map[string]any
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &decoded), rec.Body.String())
	return rec, decoded
}

func TestXiaocongGatewayE2EAcceptance(t *testing.T) {
	r := setupGatewayE2E(t)

	var lineBFail atomic.Bool
	var pollCount atomic.Int32
	lineA := &gatewayE2ECapture{}
	lineB := &gatewayE2ECapture{}

	serverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		lineA.record(req)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":500,"msg":"line A down"}`))
	}))
	defer serverA.Close()

	serverB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if req.Method == http.MethodPost {
			lineB.record(req)
			if lineBFail.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":500,"msg":"line B down"}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"up-123","status":"PENDING"}}`))
			return
		}
		count := pollCount.Add(1)
		if count <= 2 {
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"up-123","status":"RUNNING"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"up-123","status":"SUCCESS","video_url":"https://cdn.example.com/out.mp4","extra":{"k":1}}}`))
	}))
	defer serverB.Close()

	configBody := map[string]any{
		"version": 1,
		"groups": []map[string]any{
			{"id": "g1", "name": "视频生成-默认组", "type": "video", "pollingEnabled": true, "maxAttempts": 2, "enabled": true},
		},
		"lines": []map[string]any{
			{
				"id": "lineA", "code": "line_a", "name": "线路A", "type": "video", "groupId": "g1", "weight": 100, "enabled": true,
				"provider": map[string]any{
					"baseUrl": serverA.URL, "protocol": "http", "apiKey": "sk-line-a-secret-key",
					"taskPath": "/v1/generate", "pollPath": "/v1/tasks/{remote_id}", "timeoutSec": 5,
				},
			},
			{
				"id": "lineB", "code": "line_b", "name": "线路B", "type": "video", "groupId": "g1", "weight": 50, "enabled": true,
				"provider": map[string]any{
					"baseUrl": serverB.URL, "protocol": "http", "apiKey": "sk-line-b-secret-key",
					"taskPath": "/v1/generate", "pollPath": "/v1/tasks/{remote_id}", "timeoutSec": 5,
				},
			},
		},
		"workflows": []map[string]any{
			{
				"id": "wf1", "apiCode": "video_generate", "name": "音频驱动视频生成", "type": "video", "enabled": true, "defaultGroupId": "g1",
				"inputSchema": []map[string]any{
					{"key": "model", "type": "string", "required": true},
					{"key": "audio_url", "type": "string"},
					{"key": "prompt", "type": "string"},
					{"key": "seconds", "type": "number"},
					{
						"key": "qt_data", "type": "object",
						"children": []map[string]any{{"key": "qt_A", "type": "string"}, {"key": "qt_b", "type": "string"}},
					},
				},
				"bindings": []map[string]any{
					gatewayE2EBinding("line_a"),
					gatewayE2EBinding("line_b"),
				},
				"outputTemplate": map[string]any{
					"code":      "{{code}}",
					"id":        "{{id}}",
					"status":    "{{status}}",
					"video_url": "{{video_url}}",
					"ys_data":   "{{ys_data}}",
				},
				"poll": map[string]any{"intervalSec": 1, "maxDurationSec": 15},
			},
		},
	}

	// Admin save + masked readback.
	rec, saved := gatewayE2ERequest(t, r, http.MethodPut, "/api/xiaocong/gateway/config", configBody)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, true, saved["success"], rec.Body.String())
	savedCfg := saved["data"].(map[string]any)["config"].(map[string]any)
	savedLines := savedCfg["lines"].([]any)
	apiKey := savedLines[0].(map[string]any)["provider"].(map[string]any)["apiKey"].(string)
	assert.Contains(t, apiKey, "••••")
	assert.NotContains(t, apiKey, "sk-line-a-secret-key")

	_, loaded := gatewayE2ERequest(t, r, http.MethodGet, "/api/xiaocong/gateway/config", nil)
	loadedCfg := loaded["data"].(map[string]any)["config"].(map[string]any)
	loadedKey := loadedCfg["lines"].([]any)[0].(map[string]any)["provider"].(map[string]any)["apiKey"].(string)
	assert.Contains(t, loadedKey, "••••")
	assert.Len(t, loadedCfg["groups"].([]any), 1)

	// Stale updatedAt is rejected with 409.
	stale := map[string]any{}
	for key, value := range configBody {
		stale[key] = value
	}
	stale["updatedAt"] = savedCfg["updatedAt"].(float64) - 1
	staleRec, _ := gatewayE2ERequest(t, r, http.MethodPut, "/api/xiaocong/gateway/config", stale)
	assert.Equal(t, http.StatusConflict, staleRec.Code)

	input := map[string]any{
		"api_code":  "video_generate",
		"xianlu":    "line_a",
		"model":     "v1",
		"audio_url": "https://files.example.com/a.mp3",
		"prompt":    "你好",
		"qt_data":   map[string]any{"qt_A": "A值"},
	}
	rec, submit := gatewayE2ERequest(t, r, http.MethodPost, "/v1/xiaocong/gateway/task", input)
	require.Equal(t, 0.0, submit["code"])
	taskID := submit["data"].(map[string]any)["task_id"].(string)
	require.True(t, strings.HasPrefix(taskID, "gw_"))

	result := waitGatewayE2ETask(t, r, taskID, "success", 12*time.Second)
	taskData := result["data"].(map[string]any)
	assert.Equal(t, 2.0, taskData["attempts"])
	rendered := taskData["result"].(map[string]any)
	assert.Equal(t, 0.0, rendered["code"])
	assert.Equal(t, "up-123", rendered["id"])
	assert.Equal(t, "success", rendered["status"])
	assert.Equal(t, "https://cdn.example.com/out.mp4", rendered["video_url"])
	ysData := rendered["ys_data"].(map[string]any)
	assert.Equal(t, "up-123", ysData["task_id"])
	assert.Equal(t, map[string]any{"k": 1.0}, ysData["extra"])

	// Line A failed first, line B received the translated body with defaults.
	hitsA, _, lastA := lineA.snapshot()
	assert.GreaterOrEqual(t, hitsA, 1)
	assert.Equal(t, "v1", lastA["model"])
	hitsB, authB, lastB := lineB.snapshot()
	assert.GreaterOrEqual(t, hitsB, 1)
	assert.Equal(t, "Bearer sk-line-b-secret-key", authB)
	assert.Equal(t, "https://files.example.com/a.mp3", lastB["audioURL"])
	assert.NotContains(t, lastB, "audio_url")
	assert.Equal(t, "你好", lastB["prompt"])
	assert.Equal(t, 5.0, lastB["seconds"])
	qtData := lastB["qt_data"].(map[string]any)
	assert.Equal(t, "A值", qtData["cesA"])
	assert.Equal(t, "视频", qtData["cesB"])

	// Admin task list + detail expose attempts and attempt log.
	_, list := gatewayE2ERequest(t, r, http.MethodGet, "/api/xiaocong/gateway/tasks?apiCode=video_generate&status=success", nil)
	listData := list["data"].(map[string]any)
	assert.GreaterOrEqual(t, listData["total"].(float64), 1.0)
	_, detail := gatewayE2ERequest(t, r, http.MethodGet, "/api/xiaocong/gateway/tasks/"+taskID, nil)
	attemptsLog := detail["data"].(map[string]any)["task"].(map[string]any)["attempts_log"].(string)
	assert.Contains(t, attemptsLog, "line_a")
	assert.Contains(t, attemptsLog, "line_b")

	// Test-run (preview only) follows specified line first then weight order, and does not call upstream.
	hitsBBeforePreview, _, _ := lineB.snapshot()
	_, testRun := gatewayE2ERequest(t, r, http.MethodPost, "/api/xiaocong/gateway/test-run", map[string]any{
		"apiCode": "video_generate",
		"xianlu":  "line_b",
		"input":   map[string]any{"model": "v1", "audio_url": "https://files.example.com/a.mp3", "qt_data": map[string]any{"qt_A": "A值"}},
		"send":    false,
	})
	require.Equal(t, true, testRun["success"], fmt.Sprintf("%v", testRun))
	testResult := testRun["data"].(map[string]any)["result"].(map[string]any)
	candidates := testResult["candidates"].([]any)
	require.Len(t, candidates, 2)
	assert.Equal(t, "line_b", candidates[0].(map[string]any)["lineCode"])
	assert.Equal(t, "line_a", candidates[1].(map[string]any)["lineCode"])
	assert.Equal(t, "POST", testResult["requestMethod"])
	assert.Equal(t, serverB.URL+"/v1/generate", testResult["requestUrl"])
	assert.Contains(t, testResult["requestBody"].(string), "audioURL")
	assert.Nil(t, testResult["upstreamHttpStatus"])
	hitsBAfterPreview, _, _ := lineB.snapshot()
	assert.Equal(t, hitsBBeforePreview, hitsBAfterPreview)

	// Downstream error codes.
	_, missingAPI := gatewayE2ERequest(t, r, http.MethodPost, "/v1/xiaocong/gateway/task", map[string]any{"xianlu": "line_a"})
	assert.Equal(t, float64(service.XiaocongGatewayErrCodeInvalidParams), missingAPI["code"])
	_, unknownWf := gatewayE2ERequest(t, r, http.MethodPost, "/v1/xiaocong/gateway/task", map[string]any{"api_code": "nope"})
	assert.Equal(t, float64(service.XiaocongGatewayErrCodeWorkflowNotFound), unknownWf["code"])
	_, unknownLine := gatewayE2ERequest(t, r, http.MethodPost, "/v1/xiaocong/gateway/task", map[string]any{"api_code": "video_generate", "xianlu": "line_x", "model": "v1"})
	assert.Equal(t, float64(service.XiaocongGatewayErrCodeLineNotFound), unknownLine["code"])

	// All lines fail -> task failed; retry after upstream recovers -> success.
	lineBFail.Store(true)
	rec, submitFailed := gatewayE2ERequest(t, r, http.MethodPost, "/v1/xiaocong/gateway/task", map[string]any{
		"api_code": "video_generate",
		"xianlu":   "line_a",
		"model":    "v1",
	})
	require.Equal(t, 0.0, submitFailed["code"])
	failedID := submitFailed["data"].(map[string]any)["task_id"].(string)
	failedResult := waitGatewayE2ETask(t, r, failedID, "failed", 8*time.Second)
	assert.Equal(t, 2.0, failedResult["data"].(map[string]any)["attempts"])
	assert.NotEmpty(t, failedResult["data"].(map[string]any)["error"])

	lineBFail.Store(false)
	pollCount.Store(2) // next poll on line B returns SUCCESS immediately
	rec, retried := gatewayE2ERequest(t, r, http.MethodPost, "/api/xiaocong/gateway/tasks/"+failedID+"/retry", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, true, retried["success"], rec.Body.String())
	retriedResult := waitGatewayE2ETask(t, r, failedID, "success", 10*time.Second)
	assert.Equal(t, 2.0, retriedResult["data"].(map[string]any)["attempts"])

	// JSON sanity: the task detail endpoint returns valid JSON with the expected id.
	rawDetail, err := json.Marshal(detail)
	require.NoError(t, err)
	assert.Contains(t, string(rawDetail), "video_generate")
}

func gatewayE2EBinding(lineCode string) map[string]any {
	return map[string]any{
		"lineCode": lineCode,
		"enabled":  true,
		"requestMapping": map[string]any{
			"model":    "{{model}}",
			"audioURL": "{{audio_url}}",
			"prompt":   "{{prompt}}",
			"seconds":  "{{seconds | default: 5}}",
			"qt_data": map[string]any{
				"cesA": "{{qt_data.qt_A}}",
				"cesB": "{{qt_data.qt_b | default: 视频}}",
			},
		},
		"responseFields": map[string]any{
			"code":     "code",
			"id":       "data.task_id",
			"status":   "data.status",
			"videoUrl": "data.video_url",
			"ysData":   "data",
		},
		"statusMap": map[string]any{
			"pending": []string{"PENDING", "RUNNING"},
			"success": []string{"SUCCESS"},
			"failed":  []string{"FAILED"},
		},
	}
}

func waitGatewayE2ETask(t *testing.T, r *gin.Engine, id, wantStatus string, timeout time.Duration) map[string]any {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last map[string]any
	for time.Now().Before(deadline) {
		_, resp := gatewayE2ERequest(t, r, http.MethodGet, "/v1/xiaocong/gateway/task/"+id, nil)
		last = resp
		if data, ok := resp["data"].(map[string]any); ok && data["status"] == wantStatus {
			return resp
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("task %s did not reach %s in %s; last=%v", id, wantStatus, timeout, last)
	return nil
}
