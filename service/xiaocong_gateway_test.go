package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupXiaocongGatewayTestEnv(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	previousType := common.MainDatabaseType()
	previousOptionMap := common.OptionMap

	database, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, database.AutoMigrate(&model.XiaocongGatewayTask{}, &model.Option{}))

	model.DB = database
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	common.OptionMapRWMutex.Lock()
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()

	t.Cleanup(func() {
		model.DB = previousDB
		common.SetMainDatabaseType(previousType)
		common.OptionMapRWMutex.Lock()
		common.OptionMap = previousOptionMap
		common.OptionMapRWMutex.Unlock()
	})
	return database
}

func waitForGatewayTask(t *testing.T, taskID string, wantStatus string) *model.XiaocongGatewayTask {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		task, err := model.GetXiaocongGatewayTask(taskID)
		require.NoError(t, err)
		if task.Status == wantStatus {
			return task
		}
		time.Sleep(20 * time.Millisecond)
	}
	task, err := model.GetXiaocongGatewayTask(taskID)
	require.NoError(t, err)
	require.Failf(t, "task did not reach expected status", "status=%s error=%s", task.Status, task.Error)
	return task
}

func TestXiaocongGatewayMapArrayTemplate(t *testing.T) {
	input := map[string]any{
		"imgs": []any{
			"https://cdn/a.png",
			map[string]any{"image_url": "https://cdn/b.png"},
			map[string]any{"type": "image", "url": "https://cdn/c.png"},
		},
	}
	typeURLMapping := map[string]any{
		"imgs": map[string]any{
			"$map": "{{imgs}}",
			"$as": map[string]any{
				"type": "image",
				"url":  "{{item.url}}",
			},
		},
	}
	rendered := RenderXiaocongGatewayRequest(typeURLMapping, input).(map[string]any)
	assert.Equal(t, []any{
		map[string]any{"type": "image", "url": "https://cdn/a.png"},
		map[string]any{"type": "image", "url": "https://cdn/b.png"},
		map[string]any{"type": "image", "url": "https://cdn/c.png"},
	}, rendered["imgs"])

	imageURLMapping := map[string]any{
		"imgs": map[string]any{
			"$map": "{{imgs}}",
			"$as":  map[string]any{"image_url": "{{item.url}}"},
		},
	}
	rendered = RenderXiaocongGatewayRequest(imageURLMapping, input).(map[string]any)
	assert.Equal(t, []any{
		map[string]any{"image_url": "https://cdn/a.png"},
		map[string]any{"image_url": "https://cdn/b.png"},
		map[string]any{"image_url": "https://cdn/c.png"},
	}, rendered["imgs"])

	urlMapping := map[string]any{
		"imgs": map[string]any{
			"$map": "{{imgs}}",
			"$as":  "{{item.url}}",
		},
	}
	rendered = RenderXiaocongGatewayRequest(urlMapping, input).(map[string]any)
	assert.Equal(t, []any{"https://cdn/a.png", "https://cdn/b.png", "https://cdn/c.png"}, rendered["imgs"])

	// Empty or missing source arrays still produce an empty JSON array by default.
	rendered = RenderXiaocongGatewayRequest(typeURLMapping, map[string]any{"imgs": []any{}}).(map[string]any)
	assert.Equal(t, []any{}, rendered["imgs"])
	rendered = RenderXiaocongGatewayRequest(typeURLMapping, map[string]any{}).(map[string]any)
	assert.Equal(t, []any{}, rendered["imgs"])

	// With $omitWhenEmpty the field is omitted when no images are supplied,
	// while non-empty arrays still render normally.
	omitMapping := map[string]any{
		"prompt": "{{prompt}}",
		"imgs": map[string]any{
			"$map":           "{{imgs}}",
			"$as":            map[string]any{"image_url": "{{item.url}}"},
			"$omitWhenEmpty": true,
		},
	}
	rendered = RenderXiaocongGatewayRequest(omitMapping, map[string]any{"prompt": "p"}).(map[string]any)
	_, hasImgs := rendered["imgs"]
	assert.False(t, hasImgs)
	assert.Equal(t, "p", rendered["prompt"])
	rendered = RenderXiaocongGatewayRequest(omitMapping, map[string]any{"prompt": "p", "imgs": []any{"https://cdn/a.png"}}).(map[string]any)
	assert.Equal(t, []any{map[string]any{"image_url": "https://cdn/a.png"}}, rendered["imgs"])

	// With $default the configured array is used when the downstream array is
	// missing, blank or empty, and still goes through the element template.
	defaultMapping := map[string]any{
		"prompt": "{{prompt}}",
		"imgs": map[string]any{
			"$map": "{{imgs}}",
			"$as":  map[string]any{"type": "image", "url": "{{item.url}}"},
			"$default": []any{
				"https://cdn/default.png",
				map[string]any{"image_url": "https://cdn/default2.png"},
			},
			"$omitWhenEmpty": true,
		},
	}
	wantDefault := []any{
		map[string]any{"type": "image", "url": "https://cdn/default.png"},
		map[string]any{"type": "image", "url": "https://cdn/default2.png"},
	}
	for _, input := range []map[string]any{
		{"prompt": "p"},
		{"prompt": "p", "imgs": nil},
		{"prompt": "p", "imgs": "   "},
		{"prompt": "p", "imgs": []any{}},
	} {
		rendered = RenderXiaocongGatewayRequest(defaultMapping, input).(map[string]any)
		assert.Equal(t, wantDefault, rendered["imgs"])
	}
	// A real downstream array always wins over the default.
	rendered = RenderXiaocongGatewayRequest(defaultMapping, map[string]any{
		"prompt": "p",
		"imgs":   []any{"https://cdn/actual.png"},
	}).(map[string]any)
	assert.Equal(t, []any{map[string]any{"type": "image", "url": "https://cdn/actual.png"}}, rendered["imgs"])

	// Hand-written mappings may provide the default as a JSON-encoded array.
	jsonDefaultMapping := map[string]any{
		"imgs": map[string]any{
			"$map":     "{{imgs}}",
			"$as":      "{{item.url}}",
			"$default": `["https://cdn/default3.png"]`,
		},
	}
	rendered = RenderXiaocongGatewayRequest(jsonDefaultMapping, map[string]any{}).(map[string]any)
	assert.Equal(t, []any{"https://cdn/default3.png"}, rendered["imgs"])
}

func TestXiaocongGatewayRenderAndClassify(t *testing.T) {
	input := map[string]any{
		"model":     "avatar-v1",
		"audio_url": "https://cdn/a.mp3",
		"qt_data":   map[string]any{"qt_A": "alpha", "qt_b": "beta"},
		"empty":     "",
		"blank":     "   ",
		"present":   "keep",
		"empty_obj": map[string]any{},
	}
	mapping := map[string]any{
		"model":    "{{model}}",
		"audioURL": "{{audio_url}}",
		"seconds":  "{{seconds | default: 5}}",
		"label":    "{{model}}-{{missing}}",
		"qt_data": map[string]any{
			"cesA": "{{qt_data.qt_A}}",
			"cesB": "{{qt_data.qt_b}}",
		},
		"object":        "{{qt_data}}",
		"absent":        "{{not_exists}}",
		"empty_default": "{{empty | default: 兜底}}",
		"blank_default": "{{blank | default: 12}}",
		"present":       "{{present | default: 兜底}}",
		"empty_obj":     "{{empty_obj | default: 兜底}}",
	}
	rendered := RenderXiaocongGatewayRequest(mapping, input).(map[string]any)
	assert.Equal(t, "avatar-v1", rendered["model"])
	assert.Equal(t, "https://cdn/a.mp3", rendered["audioURL"])
	assert.Equal(t, float64(5), rendered["seconds"])
	assert.Equal(t, "avatar-v1-", rendered["label"])
	assert.Equal(t, map[string]any{"cesA": "alpha", "cesB": "beta"}, rendered["qt_data"])
	assert.Equal(t, map[string]any{"qt_A": "alpha", "qt_b": "beta"}, rendered["object"])
	assert.Nil(t, rendered["absent"])
	assert.Equal(t, "兜底", rendered["empty_default"])
	assert.Equal(t, float64(12), rendered["blank_default"])
	assert.Equal(t, "keep", rendered["present"])
	assert.Equal(t, "兜底", rendered["empty_obj"])

	statusMap := XiaocongGatewayStatusMap{
		Pending: []string{"queued", "running"},
		Success: []string{"succeeded"},
		Failed:  []string{"failed"},
	}
	assert.Equal(t, XiaocongGatewayOutcomePending, ClassifyXiaocongGatewayOutcome(nil, "running", nil, statusMap))
	assert.Equal(t, XiaocongGatewayOutcomeSuccess, ClassifyXiaocongGatewayOutcome(nil, "SUCCEEDED", nil, statusMap))
	assert.Equal(t, XiaocongGatewayOutcomeFailed, ClassifyXiaocongGatewayOutcome(nil, "failed", "https://cdn/x.mp4", statusMap))
	assert.Equal(t, XiaocongGatewayOutcomeFailed, ClassifyXiaocongGatewayOutcome("1001", "unknown", nil, statusMap))
	assert.Equal(t, XiaocongGatewayOutcomeSuccess, ClassifyXiaocongGatewayOutcome("0", "", "https://cdn/x.mp4", statusMap))
	assert.Equal(t, XiaocongGatewayOutcomePending, ClassifyXiaocongGatewayOutcome("0", "", "", statusMap))

	output := RenderXiaocongGatewayOutput(map[string]any{
		"code":      "{{code}}",
		"id":        "{{id}}",
		"status":    "{{status}}",
		"video_url": "{{video_url}}",
		"ys_data": map[string]any{
			"video_url": "{{ys_data.data.video_url}}",
		},
	}, BuildXiaocongGatewayOutputContext("0", "t-1", "https://cdn/x.mp4", map[string]any{"data": map[string]any{"video_url": "https://cdn/x.mp4"}}, XiaocongGatewayOutcomeSuccess)).(map[string]any)
	assert.Equal(t, "0", output["code"])
	assert.Equal(t, "https://cdn/x.mp4", output["video_url"])
	assert.Equal(t, map[string]any{"video_url": "https://cdn/x.mp4"}, output["ys_data"])
}

func TestXiaocongGatewayResponseFieldNames(t *testing.T) {
	names := XiaocongGatewayResponseFieldNames{
		Code:     "ret_code",
		ID:       "task_id",
		Status:   "state",
		VideoURL: "image_url",
		YsData:   "raw_data",
	}
	extracted := XiaocongGatewayExtracted{
		Code:     "0",
		ID:       "remote-1",
		Status:   "completed",
		VideoURL: "https://cdn/out.png",
		YsData:   map[string]any{"status": "completed"},
	}
	ctx := BuildXiaocongGatewayOutputContextWithNames(extracted, names, XiaocongGatewayOutcomeSuccess)
	assert.Equal(t, "0", ctx["ret_code"])
	assert.Equal(t, "remote-1", ctx["task_id"])
	assert.Equal(t, "completed", ctx["state"])
	assert.Equal(t, "https://cdn/out.png", ctx["image_url"])
	assert.Equal(t, "success", ctx["status"])
	assert.Equal(t, "https://cdn/out.png", ctx["video_url"])
	assert.Equal(t, map[string]any{"status": "completed"}, ctx["raw_data"])

	output, err := renderGatewaySuccessOutput(&XiaocongGatewayWorkflow{}, extracted, names)
	require.NoError(t, err)
	var result map[string]any
	require.NoError(t, common.Unmarshal([]byte(output), &result))
	assert.Equal(t, "0", result["ret_code"])
	assert.Equal(t, "remote-1", result["task_id"])
	assert.Equal(t, "success", result["state"])
	assert.Equal(t, "https://cdn/out.png", result["image_url"])
	assert.Equal(t, map[string]any{"status": "completed"}, result["raw_data"])

	cfg := gatewayTestConfig(false, 1)
	cfg.Workflows[0].Bindings[0].ResponseFieldNames = XiaocongGatewayResponseFieldNames{Code: "dup", ID: "dup"}
	err = NormalizeXiaocongGatewayConfig(&cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "返回变量名重复")

	cfg = gatewayTestConfig(false, 1)
	cfg.Workflows[0].Bindings[0].ResponseFieldNames = XiaocongGatewayResponseFieldNames{Code: "status"}
	err = NormalizeXiaocongGatewayConfig(&cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "系统保留")

	cfg = gatewayTestConfig(false, 1)
	cfg.Workflows[0].Bindings[0].ResponseFieldNames = XiaocongGatewayResponseFieldNames{}
	require.NoError(t, NormalizeXiaocongGatewayConfig(&cfg))
	assert.Equal(t, "video_url", cfg.Workflows[0].Bindings[0].ResponseFieldNames.VideoURL)
}

func gatewayTestResponseFields() XiaocongGatewayResponseFields {
	return XiaocongGatewayResponseFields{Code: "code", ID: "data.task_id", Status: "data.status", VideoURL: "data.video_url", YsData: "$"}
}

func gatewayTestStatusMap() XiaocongGatewayStatusMap {
	return XiaocongGatewayStatusMap{Pending: []string{"queued"}, Success: []string{"succeeded"}, Failed: []string{"failed"}}
}

func gatewayTestConfig(pollingEnabled bool, maxAttempts int) XiaocongGatewayConfig {
	return XiaocongGatewayConfig{
		Version: 1,
		Groups: []XiaocongGatewayGroup{
			{ID: "grp_video", Name: "视频组", Type: XiaocongGatewayTypeVideo, PollingEnabled: pollingEnabled, MaxAttempts: maxAttempts, Enabled: true},
			{ID: "grp_audio", Name: "音频组", Type: XiaocongGatewayTypeAudio, Enabled: true},
		},
		Lines: []XiaocongGatewayLine{
			{ID: "l_a", Code: "线路A", Name: "线路A", Type: XiaocongGatewayTypeVideo, GroupID: "grp_video", Weight: 10, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: "https://a.example.com", Protocol: "http", TaskPath: "/v1/generate", PollPath: "/v1/tasks/{remote_id}"}},
			{ID: "l_b", Code: "线路B", Name: "线路B", Type: XiaocongGatewayTypeVideo, GroupID: "grp_video", Weight: 50, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: "https://b.example.com", Protocol: "http", TaskPath: "/v1/generate", PollPath: "/v1/tasks/{remote_id}"}},
			{ID: "l_c", Code: "线路C", Name: "线路C", Type: XiaocongGatewayTypeVideo, GroupID: "grp_video", Weight: 30, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: "https://c.example.com", Protocol: "http", TaskPath: "/v1/generate", PollPath: "/v1/tasks/{remote_id}"}},
			{ID: "l_d", Code: "线路D", Name: "线路D", Type: XiaocongGatewayTypeAudio, GroupID: "grp_audio", Weight: 99, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: "https://d.example.com", Protocol: "http", TaskPath: "/v1/generate", PollPath: "/v1/tasks/{remote_id}"}},
		},
		Workflows: []XiaocongGatewayWorkflow{{
			ID: "wf_video", ApiCode: "video_avatar", Name: "数字人视频", Type: XiaocongGatewayTypeVideo, Enabled: true,
			DefaultGroupID: "grp_video",
			Bindings: []XiaocongGatewayBinding{
				{LineCode: "线路A", Enabled: true, RequestMapping: map[string]any{"model": "{{model}}"}, ResponseFields: gatewayTestResponseFields(), StatusMap: gatewayTestStatusMap()},
				{LineCode: "线路B", Enabled: true, RequestMapping: map[string]any{"model": "{{model}}"}, ResponseFields: gatewayTestResponseFields(), StatusMap: gatewayTestStatusMap()},
				{LineCode: "线路C", Enabled: true, RequestMapping: map[string]any{"model": "{{model}}"}, ResponseFields: gatewayTestResponseFields(), StatusMap: gatewayTestStatusMap()},
			},
		}},
	}
}

func TestXiaocongGatewayBuildCandidates(t *testing.T) {
	cfg := gatewayTestConfig(true, 3)
	workflow := cfg.Workflows[0]

	candidates, err := buildGatewayCandidates(cfg, workflow, "线路A")
	require.NoError(t, err)
	codes := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		codes = append(codes, candidate.Line.Code)
	}
	assert.Equal(t, []string{"线路A", "线路B", "线路C"}, codes)

	candidates, err = buildGatewayCandidates(cfg, workflow, "")
	require.NoError(t, err)
	codes = codes[:0]
	for _, candidate := range candidates {
		codes = append(codes, candidate.Line.Code)
	}
	assert.Equal(t, []string{"线路B", "线路C", "线路A"}, codes)

	_, err = buildGatewayCandidates(cfg, workflow, "线路D")
	var gatewayErr *XiaocongGatewayError
	require.ErrorAs(t, err, &gatewayErr)
	assert.Equal(t, XiaocongGatewayErrCodeLineNotFound, gatewayErr.Code)

	noPolling := gatewayTestConfig(false, 3)
	candidates, err = buildGatewayCandidates(noPolling, noPolling.Workflows[0], "线路A")
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	assert.Equal(t, "线路A", candidates[0].Line.Code)

	limited := gatewayTestConfig(true, 2)
	candidates, err = buildGatewayCandidates(limited, limited.Workflows[0], "线路A")
	require.NoError(t, err)
	require.Len(t, candidates, 2)
	assert.Equal(t, "线路A", candidates[0].Line.Code)
	assert.Equal(t, "线路B", candidates[1].Line.Code)
}

func TestXiaocongGatewayConfigSecretMasking(t *testing.T) {
	setupXiaocongGatewayTestEnv(t)

	cfg := gatewayTestConfig(true, 2)
	cfg.Lines[0].Provider.ApiKey = "sk-secret-key-1234"
	cfg.Lines[0].Provider.ApiSecret = "secret-5678-abcdef"
	saved, err := SaveXiaocongGatewayConfig(cfg)
	require.NoError(t, err)
	assert.NotEqual(t, "sk-secret-key-1234", saved.Lines[0].Provider.ApiKey)
	assert.Contains(t, saved.Lines[0].Provider.ApiKey, "••••")

	stored := ReadXiaocongGatewayConfig()
	assert.Equal(t, "sk-secret-key-1234", stored.Lines[0].Provider.ApiKey)
	assert.Equal(t, "secret-5678-abcdef", stored.Lines[0].Provider.ApiSecret)

	// Submitting the masked config back plus an empty secret must keep the
	// original stored secrets.
	savedAgain, err := SaveXiaocongGatewayConfig(saved)
	require.NoError(t, err)
	storedAgain := ReadXiaocongGatewayConfig()
	assert.Equal(t, "sk-secret-key-1234", storedAgain.Lines[0].Provider.ApiKey)
	assert.Equal(t, "secret-5678-abcdef", storedAgain.Lines[0].Provider.ApiSecret)
	assert.Equal(t, savedAgain.Lines[0].Provider.ApiKey, saved.Lines[0].Provider.ApiKey)

	// A new secret replaces the stored one.
	cfg2 := savedAgain
	cfg2.Lines[0].Provider.ApiKey = "sk-new-key-9999"
	_, err = SaveXiaocongGatewayConfig(cfg2)
	require.NoError(t, err)
	assert.Equal(t, "sk-new-key-9999", ReadXiaocongGatewayConfig().Lines[0].Provider.ApiKey)
}

func TestXiaocongGatewayValidation(t *testing.T) {
	cfg := gatewayTestConfig(true, 2)
	err := NormalizeXiaocongGatewayConfig(&cfg)
	require.NoError(t, err)
	assert.Equal(t, XiaocongGatewayResponseModeAuto, cfg.Workflows[0].ResponseMode)
	assert.Equal(t, XiaocongGatewayDefaultTimeoutSec, cfg.Lines[0].Provider.TimeoutSec)
	assert.Equal(t, XiaocongGatewayDefaultPollIntervalSec, cfg.Workflows[0].Poll.IntervalSec)
	assert.Equal(t, XiaocongGatewayDefaultPollMaxSec, cfg.Workflows[0].Poll.MaxDurationSec)

	syncCfg := gatewayTestConfig(true, 2)
	syncCfg.Workflows[0].ResponseMode = "sync"
	require.NoError(t, NormalizeXiaocongGatewayConfig(&syncCfg))
	assert.Equal(t, XiaocongGatewayResponseModeSync, syncCfg.Workflows[0].ResponseMode)
	syncCfg.Workflows[0].ResponseMode = "bogus"
	require.NoError(t, NormalizeXiaocongGatewayConfig(&syncCfg))
	assert.Equal(t, XiaocongGatewayResponseModeAuto, syncCfg.Workflows[0].ResponseMode)

	// A sync workflow returned with an explicit pending status should fail
	// instead of silently polling or reporting an empty result as success.
	pendingOutcome, pendingMsg := resolveGatewaySubmissionOutcome(
		XiaocongGatewayWorkflow{ResponseMode: XiaocongGatewayResponseModeSync},
		XiaocongGatewayBinding{StatusMap: XiaocongGatewayStatusMap{Pending: []string{"queued"}}},
		XiaocongGatewayExtracted{Status: "queued"},
	)
	assert.Equal(t, XiaocongGatewayOutcomeFailed, pendingOutcome)
	assert.Contains(t, pendingMsg, "异步轮询")

	bad := gatewayTestConfig(true, 2)
	bad.Lines[0].Provider.BaseURL = "ftp://bad.example.com"
	require.Error(t, NormalizeXiaocongGatewayConfig(&bad))

	dup := gatewayTestConfig(true, 2)
	dup.Lines[1].Code = dup.Lines[0].Code
	require.Error(t, NormalizeXiaocongGatewayConfig(&dup))
}

func TestXiaocongGatewayRunnerFailoverAndPolling(t *testing.T) {
	setupXiaocongGatewayTestEnv(t)

	var mu sync.Mutex
	lineBCalls := 0
	var lineABody, lineBBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/v1/generate":
			switch r.Header.Get("Authorization") {
			case "Bearer key-a":
				mu.Lock()
				lineABody = string(body)
				mu.Unlock()
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"line a down"}`))
			case "Bearer key-b":
				mu.Lock()
				lineBCalls++
				lineBBody = string(body)
				mu.Unlock()
				_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"remote-1","status":"queued"}}`))
			default:
				w.WriteHeader(http.StatusUnauthorized)
			}
		case "/v1/tasks/remote-1":
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"remote-1","status":"succeeded","video_url":"https://cdn.example.com/out.mp4"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := XiaocongGatewayConfig{
		Version: 1,
		Groups: []XiaocongGatewayGroup{
			{ID: "grp_video", Name: "视频组", Type: XiaocongGatewayTypeVideo, PollingEnabled: true, MaxAttempts: 3, Enabled: true},
		},
		Lines: []XiaocongGatewayLine{
			{ID: "l_a", Code: "线路A", Name: "线路A", Type: XiaocongGatewayTypeVideo, GroupID: "grp_video", Weight: 100, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: server.URL, Protocol: "http", ApiKey: "key-a", TaskPath: "/v1/generate", PollPath: "/v1/tasks/{remote_id}"}},
			{ID: "l_b", Code: "线路B", Name: "线路B", Type: XiaocongGatewayTypeVideo, GroupID: "grp_video", Weight: 50, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: server.URL, Protocol: "http", ApiKey: "key-b", TaskPath: "/v1/generate", PollPath: "/v1/tasks/{remote_id}"}},
		},
		Workflows: []XiaocongGatewayWorkflow{{
			ID: "wf_video", ApiCode: "video_avatar", Name: "数字人视频", Type: XiaocongGatewayTypeVideo, Enabled: true,
			DefaultGroupID: "grp_video",
			InputSchema: []XiaocongGatewayInputField{
				{Key: "model", Type: "string", Required: true},
				{Key: "audio_url", Type: "string", Required: true},
			},
			Bindings: []XiaocongGatewayBinding{
				{
					LineCode: "线路A", Enabled: true,
					RequestMapping: map[string]any{
						"model":    "{{model}}",
						"audioURL": "{{audio_url}}",
						"qt_data":  map[string]any{"cesA": "{{qt_data.qt_A}}"},
					},
					ResponseFields: XiaocongGatewayResponseFields{Code: "code", ID: "data.task_id", Status: "data.status", VideoURL: "data.video_url", YsData: "$"},
					StatusMap:      XiaocongGatewayStatusMap{Pending: []string{"queued"}, Success: []string{"succeeded"}, Failed: []string{"failed"}},
				},
				{
					LineCode: "线路B", Enabled: true,
					RequestMapping: map[string]any{
						"model":    "{{model}}",
						"audioURL": "{{audio_url}}",
						"seconds":  "{{seconds | default: 5}}",
						"qt_data":  map[string]any{"cesA": "{{qt_data.qt_A}}"},
					},
					ResponseFields: XiaocongGatewayResponseFields{Code: "code", ID: "data.task_id", Status: "data.status", VideoURL: "data.video_url", YsData: "$"},
					StatusMap:      XiaocongGatewayStatusMap{Pending: []string{"queued"}, Success: []string{"succeeded"}, Failed: []string{"failed"}},
				},
			},
			OutputTemplate: map[string]any{
				"code":      "{{code}}",
				"id":        "{{id}}",
				"status":    "{{status}}",
				"video_url": "{{video_url}}",
				"ys_data":   map[string]any{"video_url": "{{ys_data.data.video_url}}"},
			},
			Poll: XiaocongGatewayPollConfig{IntervalSec: 1, MaxDurationSec: 10},
		}},
	}
	_, err := SaveXiaocongGatewayConfig(cfg)
	require.NoError(t, err)

	task, err := SubmitXiaocongGatewayTask(7, 9, "video_avatar", "线路A", map[string]any{
		"model":     "avatar-v1",
		"audio_url": "https://cdn.example.com/a.mp3",
		"qt_data":   map[string]any{"qt_A": "alpha"},
	})
	require.NoError(t, err)
	require.Equal(t, model.XiaocongGatewayStatusPending, task.Status)

	final := waitForGatewayTask(t, task.ID, model.XiaocongGatewayStatusSuccess)
	assert.Equal(t, "线路B", final.LineCode)
	assert.Equal(t, 2, final.Attempts)
	assert.Equal(t, "remote-1", final.RemoteTaskID)

	var result map[string]any
	require.NoError(t, common.Unmarshal([]byte(final.Result), &result))
	assert.Equal(t, "remote-1", result["id"])
	assert.Equal(t, "success", result["status"])
	assert.Equal(t, "https://cdn.example.com/out.mp4", result["video_url"])
	assert.Equal(t, map[string]any{"video_url": "https://cdn.example.com/out.mp4"}, result["ys_data"])

	var logs []XiaocongGatewayAttemptLog
	require.NoError(t, common.Unmarshal([]byte(final.AttemptsLog), &logs))
	require.Len(t, logs, 2)
	assert.Equal(t, "线路A", logs[0].LineCode)
	assert.Equal(t, XiaocongGatewayOutcomeFailed, logs[0].Status)
	assert.Equal(t, "线路B", logs[1].LineCode)
	assert.Equal(t, XiaocongGatewayOutcomeSuccess, logs[1].Status)

	var sentA, sentB map[string]any
	mu.Lock()
	require.NoError(t, common.Unmarshal([]byte(lineABody), &sentA))
	require.NoError(t, common.Unmarshal([]byte(lineBBody), &sentB))
	assert.Equal(t, 1, lineBCalls)
	mu.Unlock()
	assert.Equal(t, "avatar-v1", sentA["model"])
	assert.Equal(t, "https://cdn.example.com/a.mp3", sentA["audioURL"])
	assert.Equal(t, map[string]any{"cesA": "alpha"}, sentB["qt_data"])
	assert.Equal(t, float64(5), sentB["seconds"])

	// Input validation: missing required field is rejected with 40001.
	_, err = SubmitXiaocongGatewayTask(7, 9, "video_avatar", "线路A", map[string]any{"model": "avatar-v1"})
	var gatewayErr *XiaocongGatewayError
	require.ErrorAs(t, err, &gatewayErr)
	assert.Equal(t, XiaocongGatewayErrCodeInvalidParams, gatewayErr.Code)
}

func TestXiaocongGatewayRunnerAllLinesFailed(t *testing.T) {
	setupXiaocongGatewayTestEnv(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"down"}`))
	}))
	defer server.Close()

	cfg := gatewayTestConfig(true, 2)
	for i := range cfg.Lines {
		cfg.Lines[i].Provider.BaseURL = server.URL
		cfg.Lines[i].Provider.TaskPath = "/v1/generate"
		cfg.Lines[i].Provider.PollPath = "/v1/tasks/{remote_id}"
	}
	cfg.Workflows[0].Bindings[0].ResponseFields = XiaocongGatewayResponseFields{ID: "data.task_id"}
	_, err := SaveXiaocongGatewayConfig(cfg)
	require.NoError(t, err)

	task, err := SubmitXiaocongGatewayTask(1, 2, "video_avatar", "线路A", map[string]any{"model": "m"})
	require.NoError(t, err)

	final := waitForGatewayTask(t, task.ID, model.XiaocongGatewayStatusFailed)
	assert.Equal(t, 2, final.Attempts)
	assert.Contains(t, final.Error, "线路A")
	assert.Contains(t, final.Error, "线路B")
}

func TestXiaocongGatewayRunnerResumesPolling(t *testing.T) {
	setupXiaocongGatewayTestEnv(t)

	submitCalls := 0
	pollCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/generate":
			submitCalls++
			w.WriteHeader(http.StatusInternalServerError)
		case "/v1/tasks/remote-resume":
			pollCalls++
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"remote-resume","status":"succeeded","video_url":"https://cdn.example.com/resumed.mp4"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := gatewayTestConfig(true, 2)
	for i := range cfg.Lines {
		cfg.Lines[i].Provider.BaseURL = server.URL
	}
	_, err := SaveXiaocongGatewayConfig(cfg)
	require.NoError(t, err)

	inputJSON, _ := common.Marshal(map[string]any{"model": "m"})
	task := &model.XiaocongGatewayTask{
		ID:           model.NewXiaocongGatewayTaskID(),
		UserId:       1,
		TokenId:      2,
		ApiCode:      "video_avatar",
		Xianlu:       "线路A",
		LineCode:     "线路A",
		RemoteTaskID: "remote-resume",
		Status:       model.XiaocongGatewayStatusRunning,
		Attempts:     1,
		InputData:    string(inputJSON),
	}
	require.NoError(t, model.CreateXiaocongGatewayTask(task))

	executeGatewayTask(task.ID, true)

	final, err := model.GetXiaocongGatewayTask(task.ID)
	require.NoError(t, err)
	assert.Equal(t, model.XiaocongGatewayStatusSuccess, final.Status)
	assert.Equal(t, "线路A", final.LineCode)
	assert.Contains(t, final.Result, "resumed.mp4")
	assert.Equal(t, 0, submitCalls)
	assert.GreaterOrEqual(t, pollCalls, 1)
}

func TestXiaocongGatewayPersistsProgressWhilePolling(t *testing.T) {
	setupXiaocongGatewayTestEnv(t)

	pollStarted := make(chan struct{})
	releasePoll := make(chan struct{})
	var pollOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/generate":
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"remote-progress","status":"queued"}}`))
		case "/v1/tasks/remote-progress":
			pollOnce.Do(func() { close(pollStarted) })
			<-releasePoll
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"remote-progress","status":"succeeded","video_url":"https://cdn.example.com/out.mp4"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := gatewayTestConfig(true, 1)
	cfg.Lines = cfg.Lines[:1]
	cfg.Workflows[0].Bindings = cfg.Workflows[0].Bindings[:1]
	cfg.Lines[0].Provider.BaseURL = server.URL
	cfg.Workflows[0].Poll = XiaocongGatewayPollConfig{IntervalSec: 1, MaxDurationSec: 8}
	_, err := SaveXiaocongGatewayConfig(cfg)
	require.NoError(t, err)

	task, err := SubmitXiaocongGatewayTask(1, 2, "video_avatar", "线路A", map[string]any{"model": "m"})
	require.NoError(t, err)

	select {
	case <-pollStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("polling did not start")
	}

	var inflight *model.XiaocongGatewayTask
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		inflight, err = model.GetXiaocongGatewayTask(task.ID)
		require.NoError(t, err)
		if inflight.UpstreamRequest != "" && inflight.RemoteTaskID != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	require.Equal(t, model.XiaocongGatewayStatusRunning, inflight.Status)
	assert.Contains(t, inflight.UpstreamRequest, `"model":"m"`)
	assert.Contains(t, inflight.UpstreamResponse, "remote-progress")
	assert.Equal(t, "remote-progress", inflight.RemoteTaskID)

	close(releasePoll)
	final := waitForGatewayTask(t, task.ID, model.XiaocongGatewayStatusSuccess)
	assert.Contains(t, final.Result, "out.mp4")
	assert.Equal(t, "remote-progress", final.RemoteTaskID)
}

func TestXiaocongGatewaySyncModeSkipsPolling(t *testing.T) {
	setupXiaocongGatewayTestEnv(t)

	pollCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/edits":
			_, _ = w.Write([]byte(`{"created":1700,"data":[{"url":"https://cdn.example.com/out.png"}]}`))
		default:
			if len(r.URL.Path) >= len("/v1/tasks/") && r.URL.Path[:len("/v1/tasks/")] == "/v1/tasks/" {
				pollCalls++
			}
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := XiaocongGatewayConfig{
		Version: 1,
		Groups: []XiaocongGatewayGroup{
			{ID: "grp_image", Name: "图片组", Type: XiaocongGatewayTypeImage, PollingEnabled: true, MaxAttempts: 1, Enabled: true},
		},
		Lines: []XiaocongGatewayLine{
			{ID: "l_img", Code: "klinkw", Name: "klinkw", Type: XiaocongGatewayTypeImage, GroupID: "grp_image", Weight: 100, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: server.URL, Protocol: "http", TaskPath: "/v1/images/edits", PollPath: "/v1/tasks/{remote_id}", TimeoutSec: 10}},
		},
		Workflows: []XiaocongGatewayWorkflow{{
			ID: "wf_img", ApiCode: "img2", Name: "GPT img2", Type: XiaocongGatewayTypeImage, Enabled: true,
			DefaultGroupID: "grp_image", ResponseMode: XiaocongGatewayResponseModeSync,
			InputSchema: []XiaocongGatewayInputField{{Key: "prompt", Type: "string", Required: true}},
			Bindings: []XiaocongGatewayBinding{{
				LineCode: "klinkw", Enabled: true,
				RequestMapping: map[string]any{"prompt": "{{prompt}}"},
				ResponseFields: XiaocongGatewayResponseFields{ID: "created", VideoURL: "data.0.url", YsData: "$"},
			}},
			Poll: XiaocongGatewayPollConfig{IntervalSec: 300, MaxDurationSec: 1800},
		}},
	}
	_, err := SaveXiaocongGatewayConfig(cfg)
	require.NoError(t, err)

	task, err := SubmitXiaocongGatewayTask(1, 2, "img2", "", map[string]any{"prompt": "cat"})
	require.NoError(t, err)
	final := waitForGatewayTask(t, task.ID, model.XiaocongGatewayStatusSuccess)
	assert.Contains(t, final.Result, "https://cdn.example.com/out.png")
	assert.Equal(t, 0, pollCalls)

	res, err := TestRunXiaocongGateway(XiaocongGatewayTestRunRequest{
		ApiCode: "img2",
		Input:   map[string]any{"prompt": "cat"},
		Send:    true,
	})
	require.NoError(t, err)
	assert.Equal(t, XiaocongGatewayResponseModeSync, res.ResponseMode)
	assert.Equal(t, XiaocongGatewayOutcomeSuccess, res.Outcome)
	output, ok := res.Output.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "https://cdn.example.com/out.png", output["video_url"])
}

func TestXiaocongGatewayPollPathPlaceholders(t *testing.T) {
	line := XiaocongGatewayLine{
		Provider: XiaocongGatewayProvider{
			BaseURL:  "https://api.example.com",
			PollPath: "/v1/images/tasks/{task_id}",
		},
	}
	req, err := BuildXiaocongGatewayPollRequest(line, "imgtask_123")
	require.NoError(t, err)
	assert.Equal(t, "https://api.example.com/v1/images/tasks/imgtask_123", req.URL)
}

func TestXiaocongGatewayMaskKeepsEmptyArrays(t *testing.T) {
	masked := MaskXiaocongGatewayConfig(DefaultXiaocongGatewayConfig())
	raw, err := common.Marshal(masked)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"groups":[]`)
	assert.Contains(t, string(raw), `"lines":[]`)
	assert.Contains(t, string(raw), `"workflows":[]`)

	cfg := DefaultXiaocongGatewayConfig()
	cfg.Groups = append(cfg.Groups, XiaocongGatewayGroup{ID: "grp_1", Name: "g", Type: "video", Enabled: true, PollingEnabled: true, MaxAttempts: 2})
	cfg.Workflows = append(cfg.Workflows, XiaocongGatewayWorkflow{ID: "wf_1", ApiCode: "demo", Name: "demo", Type: "video", Enabled: true})
	raw, err = common.Marshal(MaskXiaocongGatewayConfig(cfg))
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"inputSchema":[]`)
}

func TestXiaocongGatewayInputDefaults(t *testing.T) {
	fields := []XiaocongGatewayInputField{
		{Key: "model", Type: "string", Required: true, DefaultValue: "avatar-v1"},
		{Key: "seconds", Type: "number", DefaultValue: "5"},
		{Key: "hd", Type: "boolean", DefaultValue: "true"},
		{Key: "prompt", Type: "string", DefaultValue: "默认提示词"},
		{Key: "tags", Type: "array", DefaultValue: `["a","b"]`},
		{Key: "qt_data", Type: "object", Children: []XiaocongGatewayInputField{
			{Key: "qt_A", Type: "string", DefaultValue: "alpha"},
			{Key: "qt_b", Type: "string", DefaultValue: "beta"},
		}},
		{Key: "style", Type: "object", DefaultValue: `{"name":"cinema"}`, Children: []XiaocongGatewayInputField{
			{Key: "level", Type: "number", DefaultValue: "2"},
		}},
	}
	input := map[string]any{
		"model":  "",
		"prompt": "   ",
		"hd":     nil,
		"style":  map[string]any{"name": "custom"},
	}
	applyGatewayInputDefaults(fields, input)
	assert.Equal(t, "avatar-v1", input["model"])
	assert.Equal(t, float64(5), input["seconds"])
	assert.Equal(t, true, input["hd"])
	assert.Equal(t, "默认提示词", input["prompt"])
	assert.Equal(t, []any{"a", "b"}, input["tags"])
	assert.Equal(t, map[string]any{"qt_A": "alpha", "qt_b": "beta"}, input["qt_data"])
	assert.Equal(t, map[string]any{"name": "custom", "level": float64(2)}, input["style"])
	require.NoError(t, validateGatewayInput(fields, input, ""))

	// Explicitly supplied values must win over defaults.
	filled := map[string]any{"model": "custom-model", "seconds": float64(9), "hd": false}
	applyGatewayInputDefaults(fields, filled)
	assert.Equal(t, "custom-model", filled["model"])
	assert.Equal(t, float64(9), filled["seconds"])
	assert.Equal(t, false, filled["hd"])
}

func TestXiaocongGatewaySubmitAppliesInputDefaults(t *testing.T) {
	setupXiaocongGatewayTestEnv(t)
	var mu sync.Mutex
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/generate":
			raw, _ := io.ReadAll(r.Body)
			mu.Lock()
			body = string(raw)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"r-1","status":"queued"}}`))
		case "/v1/tasks/r-1":
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"r-1","status":"succeeded","video_url":"https://cdn.example.com/x.mp4"}}`))
		}
	}))
	defer server.Close()
	cfg := XiaocongGatewayConfig{
		Version: 1,
		Groups: []XiaocongGatewayGroup{
			{ID: "grp", Name: "视频组", Type: XiaocongGatewayTypeVideo, PollingEnabled: true, MaxAttempts: 1, Enabled: true},
		},
		Lines: []XiaocongGatewayLine{
			{ID: "l_a", Code: "线路A", Name: "线路A", Type: XiaocongGatewayTypeVideo, GroupID: "grp", Weight: 100, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: server.URL, Protocol: "http", ApiKey: "key", TaskPath: "/v1/generate", PollPath: "/v1/tasks/{remote_id}"}},
		},
		Workflows: []XiaocongGatewayWorkflow{{
			ID: "wf", ApiCode: "video_default", Name: "默认值", Type: XiaocongGatewayTypeVideo, Enabled: true, DefaultGroupID: "grp",
			InputSchema: []XiaocongGatewayInputField{
				{Key: "model", Type: "string", Required: true, DefaultValue: "avatar-v1"},
				{Key: "seconds", Type: "number", DefaultValue: "5"},
				{Key: "prompt", Type: "string", DefaultValue: "默认提示词"},
			},
			Bindings: []XiaocongGatewayBinding{{
				LineCode: "线路A", Enabled: true,
				RequestMapping: map[string]any{
					"model":   "{{model}}",
					"seconds": "{{seconds}}",
					"prompt":  "{{prompt | default: 映射兜底}}",
				},
				ResponseFields: gatewayTestResponseFields(),
				StatusMap:      gatewayTestStatusMap(),
			}},
			OutputTemplate: map[string]any{"id": "{{id}}", "status": "{{status}}", "video_url": "{{video_url}}"},
			Poll:           XiaocongGatewayPollConfig{IntervalSec: 1, MaxDurationSec: 10},
		}},
	}
	_, err := SaveXiaocongGatewayConfig(cfg)
	require.NoError(t, err)

	task, err := SubmitXiaocongGatewayTask(1, 1, "video_default", "", map[string]any{"prompt": ""})
	require.NoError(t, err)
	waitForGatewayTask(t, task.ID, model.XiaocongGatewayStatusSuccess)
	var sent map[string]any
	mu.Lock()
	require.NoError(t, common.Unmarshal([]byte(body), &sent))
	mu.Unlock()
	assert.Equal(t, "avatar-v1", sent["model"])
	assert.Equal(t, float64(5), sent["seconds"])
	assert.Equal(t, "默认提示词", sent["prompt"])
}

func setupGatewayBillingTestEnv(t *testing.T, userQuota, tokenQuota int) (*gorm.DB, int, int) {
	t.Helper()
	previousDB := model.DB
	previousLogDB := model.LOG_DB
	previousType := common.MainDatabaseType()
	previousOptionMap := common.OptionMap
	previousRedisEnabled := common.RedisEnabled
	previousBatchUpdateEnabled := common.BatchUpdateEnabled
	previousLogConsumeEnabled := common.LogConsumeEnabled
	previousDataExportEnabled := common.DataExportEnabled

	database, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, database.AutoMigrate(
		&model.XiaocongGatewayTask{},
		&model.Option{},
		&model.User{},
		&model.Token{},
		&model.Log{},
	))

	model.DB = database
	model.LOG_DB = database
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	common.RedisEnabled = false
	common.BatchUpdateEnabled = false
	common.LogConsumeEnabled = true
	common.DataExportEnabled = false
	common.OptionMapRWMutex.Lock()
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()

	t.Cleanup(func() {
		model.DB = previousDB
		model.LOG_DB = previousLogDB
		common.SetMainDatabaseType(previousType)
		common.RedisEnabled = previousRedisEnabled
		common.BatchUpdateEnabled = previousBatchUpdateEnabled
		common.LogConsumeEnabled = previousLogConsumeEnabled
		common.DataExportEnabled = previousDataExportEnabled
		common.OptionMapRWMutex.Lock()
		common.OptionMap = previousOptionMap
		common.OptionMapRWMutex.Unlock()
	})

	user := &model.User{
		Username:    "gw-billing-user",
		Password:    "unused-password",
		Role:        common.RoleCommonUser,
		Status:      common.UserStatusEnabled,
		Group:       "default",
		Quota:       userQuota,
		AffCode:     "gw-aff-" + t.Name(),
		AuthVersion: 1,
	}
	require.NoError(t, database.Create(user).Error)
	token := &model.Token{
		UserId:      user.Id,
		Key:         "sk-gw-billing-" + t.Name(),
		Status:      common.TokenStatusEnabled,
		Name:        "gw-billing-token",
		ExpiredTime: -1,
		RemainQuota: tokenQuota,
	}
	require.NoError(t, database.Create(token).Error)
	return database, user.Id, token.Id
}

func TestXiaocongGatewayBillingPriceResolution(t *testing.T) {
	workflow := XiaocongGatewayWorkflow{PriceQuota: 100}
	assert.Equal(t, int64(100), gatewayEffectivePriceQuota(workflow, XiaocongGatewayBinding{}))
	assert.Equal(t, int64(250), gatewayEffectivePriceQuota(workflow, XiaocongGatewayBinding{PriceQuota: 250}))
	assert.Equal(t, int64(100), gatewayEffectivePriceQuota(workflow, XiaocongGatewayBinding{PriceQuota: 0}))

	workflow.PriceQuota = 30
	candidates := []gatewayCandidate{
		{Binding: XiaocongGatewayBinding{LineCode: "A", PriceQuota: 80}},
		{Binding: XiaocongGatewayBinding{LineCode: "B", PriceQuota: 50}},
	}
	assert.Equal(t, int64(80), gatewayPrechargeQuota(workflow, candidates))
	candidates = []gatewayCandidate{
		{Binding: XiaocongGatewayBinding{LineCode: "A"}},
		{Binding: XiaocongGatewayBinding{LineCode: "B", PriceQuota: 250}},
	}
	assert.Equal(t, int64(250), gatewayPrechargeQuota(workflow, candidates))

	cfg := gatewayTestConfig(true, 2)
	cfg.Workflows[0].PriceQuota = 100
	cfg.Workflows[0].Bindings[0].PriceQuota = 60
	require.NoError(t, NormalizeXiaocongGatewayConfig(&cfg))
	cfg.Workflows[0].PriceQuota = -1
	require.Error(t, NormalizeXiaocongGatewayConfig(&cfg))
	cfg = gatewayTestConfig(true, 2)
	cfg.Workflows[0].Bindings[0].PriceQuota = -1
	require.Error(t, NormalizeXiaocongGatewayConfig(&cfg))
}

func TestXiaocongGatewayBillingSettleWithFailover(t *testing.T) {
	database, userID, tokenID := setupGatewayBillingTestEnv(t, 1000, 1000)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/generate" {
			http.NotFound(w, r)
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer key-a":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"line a down"}`))
		case "Bearer key-b":
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"remote-b","status":"succeeded","video_url":"https://cdn.example.com/ok.mp4"}}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer server.Close()

	cfg := XiaocongGatewayConfig{
		Version: 1,
		Groups: []XiaocongGatewayGroup{
			{ID: "grp_video", Name: "视频组", Type: XiaocongGatewayTypeVideo, PollingEnabled: true, MaxAttempts: 2, Enabled: true},
		},
		Lines: []XiaocongGatewayLine{
			{ID: "l_a", Code: "线路A", Name: "线路A", Type: XiaocongGatewayTypeVideo, GroupID: "grp_video", Weight: 100, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: server.URL, Protocol: "http", ApiKey: "key-a", TaskPath: "/v1/generate", PollPath: "/v1/tasks/{remote_id}"}},
			{ID: "l_b", Code: "线路B", Name: "线路B", Type: XiaocongGatewayTypeVideo, GroupID: "grp_video", Weight: 50, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: server.URL, Protocol: "http", ApiKey: "key-b", TaskPath: "/v1/generate", PollPath: "/v1/tasks/{remote_id}"}},
		},
		Workflows: []XiaocongGatewayWorkflow{{
			ID: "wf_video", ApiCode: "video_billing", Name: "计费视频", Type: XiaocongGatewayTypeVideo, Enabled: true,
			DefaultGroupID: "grp_video", ResponseMode: XiaocongGatewayResponseModeSync, PriceQuota: 30,
			InputSchema: []XiaocongGatewayInputField{{Key: "model", Type: "string", Required: true}},
			Bindings: []XiaocongGatewayBinding{
				{LineCode: "线路A", Enabled: true, PriceQuota: 80, RequestMapping: map[string]any{"model": "{{model}}"}, ResponseFields: gatewayTestResponseFields(), StatusMap: gatewayTestStatusMap()},
				{LineCode: "线路B", Enabled: true, PriceQuota: 50, RequestMapping: map[string]any{"model": "{{model}}"}, ResponseFields: gatewayTestResponseFields(), StatusMap: gatewayTestStatusMap()},
			},
			OutputTemplate: map[string]any{"id": "{{id}}", "status": "{{status}}", "video_url": "{{video_url}}"},
			Poll:           XiaocongGatewayPollConfig{IntervalSec: 1, MaxDurationSec: 10},
		}},
	}
	_, err := SaveXiaocongGatewayConfig(cfg)
	require.NoError(t, err)

	submitted, err := SubmitXiaocongGatewayTask(userID, tokenID, "video_billing", "线路A", map[string]any{"model": "m"})
	require.NoError(t, err)
	assert.Equal(t, model.XiaocongGatewayBillingStatusPrecharged, submitted.BillingStatus)
	assert.Equal(t, int64(80), submitted.PreConsumedQuota)

	final := waitForGatewayTask(t, submitted.ID, model.XiaocongGatewayStatusSuccess)
	assert.Equal(t, "线路B", final.LineCode)
	assert.Equal(t, model.XiaocongGatewayBillingStatusSettled, final.BillingStatus)
	assert.Equal(t, int64(50), final.Quota)
	assert.Equal(t, int64(80), final.PreConsumedQuota)

	var user model.User
	require.NoError(t, database.First(&user, userID).Error)
	assert.Equal(t, 950, user.Quota)
	assert.Equal(t, 50, user.UsedQuota)
	assert.Equal(t, 1, user.RequestCount)

	var token model.Token
	require.NoError(t, database.First(&token, tokenID).Error)
	assert.Equal(t, 950, token.RemainQuota)
	assert.Equal(t, 50, token.UsedQuota)

	var logs []model.Log
	require.NoError(t, database.Where("user_id = ?", userID).Order("id asc").Find(&logs).Error)
	require.Len(t, logs, 1)
	assert.Equal(t, model.LogTypeConsume, logs[0].Type)
	assert.Equal(t, 50, logs[0].Quota)
	assert.Equal(t, "xiaocong-gateway", logs[0].ModelName)
	assert.Contains(t, logs[0].Content, "线路B")
	assert.Contains(t, logs[0].Other, "gateway_task_id")
	assert.Contains(t, logs[0].Other, `"actual_quota":50`)
	assert.Contains(t, logs[0].Other, `"released_quota":30`)
}

func TestXiaocongGatewayBillingAllLinesFailedRefundAndRetry(t *testing.T) {
	database, userID, tokenID := setupGatewayBillingTestEnv(t, 500, 500)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"down"}`))
	}))
	defer server.Close()

	cfg := gatewayTestConfig(true, 2)
	for i := range cfg.Lines {
		cfg.Lines[i].Provider.BaseURL = server.URL
	}
	cfg.Workflows[0].ResponseMode = XiaocongGatewayResponseModeSync
	cfg.Workflows[0].PriceQuota = 40
	_, err := SaveXiaocongGatewayConfig(cfg)
	require.NoError(t, err)

	submitted, err := SubmitXiaocongGatewayTask(userID, tokenID, "video_avatar", "线路A", map[string]any{"model": "m"})
	require.NoError(t, err)
	final := waitForGatewayTask(t, submitted.ID, model.XiaocongGatewayStatusFailed)
	assert.Equal(t, model.XiaocongGatewayBillingStatusRefunded, final.BillingStatus)
	assert.Equal(t, int64(40), final.PreConsumedQuota)
	assert.Equal(t, int64(0), final.Quota)

	var user model.User
	require.NoError(t, database.First(&user, userID).Error)
	assert.Equal(t, 500, user.Quota)
	assert.Equal(t, 0, user.UsedQuota)
	assert.Equal(t, 0, user.RequestCount)
	var token model.Token
	require.NoError(t, database.First(&token, tokenID).Error)
	assert.Equal(t, 500, token.RemainQuota)
	assert.Equal(t, 0, token.UsedQuota)

	var logs []model.Log
	require.NoError(t, database.Where("user_id = ?", userID).Order("id asc").Find(&logs).Error)
	require.Len(t, logs, 1)
	assert.Equal(t, model.LogTypeRefund, logs[0].Type)
	assert.Equal(t, 40, logs[0].Quota)

	retried, err := RetryXiaocongGatewayTask(submitted.ID)
	require.NoError(t, err)
	assert.Equal(t, model.XiaocongGatewayStatusPending, retried.Status)
	assert.Equal(t, model.XiaocongGatewayBillingStatusPrecharged, retried.BillingStatus)
	assert.Equal(t, int64(40), retried.PreConsumedQuota)
	final = waitForGatewayTask(t, submitted.ID, model.XiaocongGatewayStatusFailed)
	assert.Equal(t, model.XiaocongGatewayBillingStatusRefunded, final.BillingStatus)

	require.NoError(t, database.First(&user, userID).Error)
	assert.Equal(t, 500, user.Quota)
	assert.Equal(t, 0, user.UsedQuota)
	assert.Equal(t, 0, user.RequestCount)
	require.NoError(t, database.First(&token, tokenID).Error)
	assert.Equal(t, 500, token.RemainQuota)
	assert.Equal(t, 0, token.UsedQuota)
	logs = nil
	require.NoError(t, database.Where("user_id = ?", userID).Order("id asc").Find(&logs).Error)
	require.Len(t, logs, 2)
	assert.Equal(t, model.LogTypeRefund, logs[1].Type)
	assert.Equal(t, 40, logs[1].Quota)
}

func TestXiaocongGatewayBillingInsufficientQuota(t *testing.T) {
	database, userID, tokenID := setupGatewayBillingTestEnv(t, 20, 100)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"r","status":"succeeded","video_url":"https://cdn.example.com/ok.mp4"}}`))
	}))
	defer server.Close()
	cfg := gatewayTestConfig(false, 1)
	for i := range cfg.Lines {
		cfg.Lines[i].Provider.BaseURL = server.URL
	}
	cfg.Workflows[0].ResponseMode = XiaocongGatewayResponseModeSync
	cfg.Workflows[0].PriceQuota = 50
	_, err := SaveXiaocongGatewayConfig(cfg)
	require.NoError(t, err)

	_, err = SubmitXiaocongGatewayTask(userID, tokenID, "video_avatar", "线路A", map[string]any{"model": "m"})
	var gatewayErr *XiaocongGatewayError
	require.ErrorAs(t, err, &gatewayErr)
	assert.Equal(t, XiaocongGatewayErrCodeInsufficientQuota, gatewayErr.Code)
	assert.Contains(t, gatewayErr.Msg, "账户剩余额度不足")

	var count int64
	require.NoError(t, database.Model(&model.XiaocongGatewayTask{}).Count(&count).Error)
	assert.Equal(t, int64(0), count)
	var user model.User
	require.NoError(t, database.First(&user, userID).Error)
	assert.Equal(t, 20, user.Quota)
	var token model.Token
	require.NoError(t, database.First(&token, tokenID).Error)
	assert.Equal(t, 100, token.RemainQuota)
	assert.Equal(t, 0, token.UsedQuota)

	// Token balance too small: token reserve fails before touching the user wallet.
	require.NoError(t, database.Model(&model.User{}).Where("id = ?", userID).Update("quota", 100).Error)
	require.NoError(t, database.Model(&model.Token{}).Where("id = ?", tokenID).Update("remain_quota", 20).Error)
	_, err = SubmitXiaocongGatewayTask(userID, tokenID, "video_avatar", "线路A", map[string]any{"model": "m"})
	gatewayErr = nil
	require.ErrorAs(t, err, &gatewayErr)
	assert.Equal(t, XiaocongGatewayErrCodeInsufficientQuota, gatewayErr.Code)
	assert.Contains(t, gatewayErr.Msg, "令牌剩余额度不足")
	require.NoError(t, database.First(&user, userID).Error)
	assert.Equal(t, 100, user.Quota)
	require.NoError(t, database.First(&token, tokenID).Error)
	assert.Equal(t, 20, token.RemainQuota)
	assert.Equal(t, 0, token.UsedQuota)
}

func TestXiaocongGatewayMapArrayFilterSwitchConcat(t *testing.T) {
	input := map[string]any{
		"prompt":   "用@图片1 的LOGO生成APP宣传广告",
		"duration": float64(5),
		"references": []any{
			map[string]any{"type": "image", "url": "https://cdn/logo.png", "name": "logo.png", "role": "first_frame"},
			map[string]any{"type": "audio", "url": "https://cdn/voice.mp3", "name": "voice.mp3"},
			map[string]any{"type": "video", "url": "https://cdn/ref.mp4", "name": "ref.mp4"},
		},
	}

	imageMapping := map[string]any{
		"images": map[string]any{
			"$map":    "{{references}}",
			"$filter": map[string]any{"type": "image"},
			"$as":     map[string]any{"file": "{{item.url}}", "role": "{{item.role | default: reference}}"},
		},
	}
	rendered := RenderXiaocongGatewayRequest(imageMapping, input).(map[string]any)
	assert.Equal(t, []any{
		map[string]any{"file": "https://cdn/logo.png", "role": "first_frame"},
	}, rendered["images"])

	multiTypeMapping := map[string]any{
		"media": map[string]any{
			"$map":    "{{references}}",
			"$filter": map[string]any{"type": []any{"audio", "video"}},
			"$as":     "{{item.url}}",
		},
	}
	rendered = RenderXiaocongGatewayRequest(multiTypeMapping, input).(map[string]any)
	assert.Equal(t, []any{"https://cdn/voice.mp3", "https://cdn/ref.mp4"}, rendered["media"])

	mediaSwitch := map[string]any{
		"$switch": "{{item.type}}",
		"cases": map[string]any{
			"image": map[string]any{"type": "image_url", "image_url": map[string]any{"url": "{{item.url}}"}},
			"audio": map[string]any{"type": "audio_url", "audio_url": map[string]any{"url": "{{item.url}}"}},
			"video": map[string]any{"type": "video_url", "video_url": map[string]any{"url": "{{item.url}}"}},
		},
		"default": map[string]any{"type": "unknown", "url": "{{item.url}}"},
	}
	switchMapping := map[string]any{
		"media": map[string]any{
			"$map": "{{references}}",
			"$as":  mediaSwitch,
		},
	}
	rendered = RenderXiaocongGatewayRequest(switchMapping, input).(map[string]any)
	assert.Equal(t, []any{
		map[string]any{"type": "image_url", "image_url": map[string]any{"url": "https://cdn/logo.png"}},
		map[string]any{"type": "audio_url", "audio_url": map[string]any{"url": "https://cdn/voice.mp3"}},
		map[string]any{"type": "video_url", "video_url": map[string]any{"url": "https://cdn/ref.mp4"}},
	}, rendered["media"])

	volcanoMapping := map[string]any{
		"model":      "seedance-2.5-1080p",
		"resolution": "720p",
		"duration":   "{{duration}}",
		"content": map[string]any{
			"$concat": []any{
				map[string]any{"type": "text", "text": "{{prompt}}"},
				map[string]any{
					"$map":    "{{references}}",
					"$filter": map[string]any{"type": "image"},
					"$as": map[string]any{
						"type":      "image_url",
						"role":      "{{item.role | default: reference_image}}",
						"image_url": map[string]any{"url": "{{item.url}}"},
					},
				},
				map[string]any{
					"$map":    "{{references}}",
					"$filter": map[string]any{"type": "video"},
					"$as":     map[string]any{"type": "video_url", "video_url": map[string]any{"url": "{{item.url}}"}},
				},
				map[string]any{
					"$map":    "{{references}}",
					"$filter": map[string]any{"type": "audio"},
					"$as":     map[string]any{"type": "audio_url", "audio_url": map[string]any{"url": "{{item.url}}"}},
				},
			},
		},
	}
	rendered = RenderXiaocongGatewayRequest(volcanoMapping, input).(map[string]any)
	assert.Equal(t, "seedance-2.5-1080p", rendered["model"])
	assert.Equal(t, float64(5), rendered["duration"])
	assert.Equal(t, []any{
		map[string]any{"type": "text", "text": "用@图片1 的LOGO生成APP宣传广告"},
		map[string]any{"type": "image_url", "role": "first_frame", "image_url": map[string]any{"url": "https://cdn/logo.png"}},
		map[string]any{"type": "video_url", "video_url": map[string]any{"url": "https://cdn/ref.mp4"}},
		map[string]any{"type": "audio_url", "audio_url": map[string]any{"url": "https://cdn/voice.mp3"}},
	}, rendered["content"])

	typeMappedReferences := map[string]any{
		"references": map[string]any{
			"$map": "{{references}}",
			"$as": map[string]any{
				"type": map[string]any{
					"$switch": "{{item.type}}",
					"cases":   map[string]any{"image": "img", "audio": "audios"},
					"default": "{{item.type}}",
				},
				"url":  "{{item.url}}",
				"name": "{{item.name}}",
			},
		},
	}
	rendered = RenderXiaocongGatewayRequest(typeMappedReferences, input).(map[string]any)
	assert.Equal(t, []any{
		map[string]any{"type": "img", "url": "https://cdn/logo.png", "name": "logo.png"},
		map[string]any{"type": "audios", "url": "https://cdn/voice.mp3", "name": "voice.mp3"},
		map[string]any{"type": "video", "url": "https://cdn/ref.mp4", "name": "ref.mp4"},
	}, rendered["references"])

	filterWithDefault := map[string]any{
		"audios": map[string]any{
			"$map":           "{{references}}",
			"$filter":        map[string]any{"type": "audio"},
			"$default":       []any{"https://cdn/default.mp3"},
			"$as":            "{{item.url}}",
			"$omitWhenEmpty": true,
		},
	}
	imageOnly := map[string]any{
		"references": []any{map[string]any{"type": "image", "url": "https://cdn/logo.png"}},
	}
	rendered = RenderXiaocongGatewayRequest(filterWithDefault, imageOnly).(map[string]any)
	_, hasAudios := rendered["audios"]
	assert.False(t, hasAudios, "explicit non-audio refs must not fall back to default")
	rendered = RenderXiaocongGatewayRequest(filterWithDefault, map[string]any{}).(map[string]any)
	assert.Equal(t, []any{"https://cdn/default.mp3"}, rendered["audios"])
}

func TestXiaocongGatewayRunnerDoesNotFailoverAfterAcceptedTaskTimeout(t *testing.T) {
	setupXiaocongGatewayTestEnv(t)

	var mu sync.Mutex
	lineBCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/generate":
			switch r.Header.Get("Authorization") {
			case "Bearer key-a":
				_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"remote-timeout","status":"queued"}}`))
			case "Bearer key-b":
				mu.Lock()
				lineBCalls++
				mu.Unlock()
				_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"remote-b","status":"succeeded","video_url":"https://cdn.example.com/b.mp4"}}`))
			}
		case "/v1/tasks/remote-timeout":
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_id":"remote-timeout","status":"queued"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := XiaocongGatewayConfig{
		Version: 1,
		Groups: []XiaocongGatewayGroup{
			{ID: "grp_video", Name: "视频组", Type: XiaocongGatewayTypeVideo, PollingEnabled: true, MaxAttempts: 2, Enabled: true},
		},
		Lines: []XiaocongGatewayLine{
			{ID: "l_a", Code: "线路A", Name: "线路A", Type: XiaocongGatewayTypeVideo, GroupID: "grp_video", Weight: 100, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: server.URL, Protocol: "http", ApiKey: "key-a", TaskPath: "/v1/generate", PollPath: "/v1/tasks/{remote_id}"}},
			{ID: "l_b", Code: "线路B", Name: "线路B", Type: XiaocongGatewayTypeVideo, GroupID: "grp_video", Weight: 50, Enabled: true,
				Provider: XiaocongGatewayProvider{BaseURL: server.URL, Protocol: "http", ApiKey: "key-b", TaskPath: "/v1/generate", PollPath: "/v1/tasks/{remote_id}"}},
		},
		Workflows: []XiaocongGatewayWorkflow{{
			ID: "wf_video", ApiCode: "video_timeout", Name: "超时测试", Type: XiaocongGatewayTypeVideo, Enabled: true,
			DefaultGroupID: "grp_video",
			InputSchema:    []XiaocongGatewayInputField{{Key: "model", Type: "string", Required: true}},
			Bindings: []XiaocongGatewayBinding{
				{LineCode: "线路A", Enabled: true, RequestMapping: map[string]any{"model": "{{model}}"}, ResponseFields: gatewayTestResponseFields(), StatusMap: gatewayTestStatusMap()},
				{LineCode: "线路B", Enabled: true, RequestMapping: map[string]any{"model": "{{model}}"}, ResponseFields: gatewayTestResponseFields(), StatusMap: gatewayTestStatusMap()},
			},
			Poll: XiaocongGatewayPollConfig{IntervalSec: 1, MaxDurationSec: 1},
		}},
	}
	_, err := SaveXiaocongGatewayConfig(cfg)
	require.NoError(t, err)

	task, err := SubmitXiaocongGatewayTask(1, 2, "video_timeout", "线路A", map[string]any{"model": "m"})
	require.NoError(t, err)
	final := waitForGatewayTask(t, task.ID, model.XiaocongGatewayStatusFailed)
	assert.Equal(t, 1, final.Attempts)
	assert.Equal(t, "线路A", final.LineCode)
	assert.Equal(t, "remote-timeout", final.RemoteTaskID)
	assert.Contains(t, final.Error, "已受理任务")
	assert.Contains(t, final.Error, "避免重复创建任务")
	mu.Lock()
	assert.Equal(t, 0, lineBCalls)
	mu.Unlock()
}
