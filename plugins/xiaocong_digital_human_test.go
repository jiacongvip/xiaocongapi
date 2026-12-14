package plugins_test

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	builtinplugins "github.com/QuantumNous/new-api/plugins"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadXiaocongDigitalHumanPlugin(t *testing.T) *jsplugin.LoadedPlugin {
	t.Helper()
	source, err := builtinplugins.Source("xiaocong-digital-human")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "xiaocong-digital-human"})
	require.NoError(t, err)
	return plugin
}

func callXiaocongDigitalHuman(t *testing.T, plugin *jsplugin.LoadedPlugin, member string, args ...any) map[string]any {
	t.Helper()
	value, err := plugin.Engine.Call(t.Context(), member, args...)
	require.NoError(t, err)
	encoded, err := common.Marshal(value)
	require.NoError(t, err)
	var result map[string]any
	require.NoError(t, common.Unmarshal(encoded, &result))
	return result
}

func TestXiaocongDigitalHumanSubmitBuildsPortalBody(t *testing.T) {
	plugin := loadXiaocongDigitalHumanPlugin(t)
	result := callXiaocongDigitalHuman(t, plugin, "buildSubmitRequest", map[string]any{
		"apiKey":        "62|session-abc",
		"baseUrl":       "http://php.local",
		"model":         "xdh-avatar-video",
		"upstreamModel": "xdh-avatar-video",
		"requestBody": map[string]any{
			"model":      "xdh-avatar-video",
			"text":       "你好，欢迎使用小葱数字人。",
			"model_code": "VPro",
			"avatar_id":  0,
			"voice_id":   0,
		},
	})

	assert.Equal(t, "http://php.local/website.php?s=portalapi%2Fdigitalavatar%2FcreateTask&platform=h5&apifrom=api", result["url"])
	assert.Equal(t, "POST", result["method"])
	assert.Equal(t, "avatar_video", result["action"])
	body := result["body"].(map[string]any)
	assert.Equal(t, "avatar_video", body["task_type"])
	assert.Equal(t, float64(62), body["aid"])
	assert.Equal(t, "session-abc", body["session_id"])
	assert.Equal(t, "你好，欢迎使用小葱数字人。", body["text"])
	assert.Equal(t, "你好，欢迎使用小葱数字人。", body["content"])
	assert.Equal(t, "VPro", body["model_code"])
	assert.NotContains(t, body, "model")
	assert.NotEmpty(t, body["request_id"])
}

func TestXiaocongDigitalHumanQueryAndStatus(t *testing.T) {
	plugin := loadXiaocongDigitalHumanPlugin(t)

	submit := callXiaocongDigitalHuman(t, plugin, "parseSubmitResponse", map[string]any{}, map[string]any{
		"body": map[string]any{
			"status": 1,
			"data":   map[string]any{"id": 11, "status": 0, "task_type": "avatar_video"},
		},
	})
	assert.Equal(t, "11", submit["taskId"])

	query := callXiaocongDigitalHuman(t, plugin, "buildQueryRequest", map[string]any{
		"apiKey":  "62|session-abc",
		"baseUrl": "http://php.local",
		"taskId":  "11",
	})
	queryBody := query["body"].(map[string]any)
	assert.Equal(t, float64(11), queryBody["id"])
	assert.Equal(t, float64(62), queryBody["aid"])
	assert.Equal(t, "session-abc", queryBody["session_id"])

	success := callXiaocongDigitalHuman(t, plugin, "parseTaskResult", map[string]any{}, map[string]any{
		"status": 1,
		"data":   map[string]any{"status": 2, "task_type": "avatar_video", "video_url": "https://cdn.example/v.mp4"},
	})
	assert.Equal(t, "SUCCESS", success["status"])
	assert.Equal(t, "https://cdn.example/v.mp4", success["url"])

	failure := callXiaocongDigitalHuman(t, plugin, "parseTaskResult", map[string]any{}, map[string]any{
		"status": 1,
		"data":   map[string]any{"status": 3, "error_msg": "provider rejected"},
	})
	assert.Equal(t, "FAILURE", failure["status"])
	assert.Equal(t, "provider rejected", failure["reason"])

	unknown := callXiaocongDigitalHuman(t, plugin, "parseTaskResult", map[string]any{}, map[string]any{
		"status": 1,
		"data":   map[string]any{"status": 99},
	})
	assert.Equal(t, "UNKNOWN", unknown["status"])
}

func TestXiaocongDigitalHumanUsage(t *testing.T) {
	plugin := loadXiaocongDigitalHumanPlugin(t)

	avatarUsage := callXiaocongDigitalHuman(t, plugin, "extractUsage", map[string]any{
		"model":       "xdh-avatar-video",
		"requestBody": map[string]any{"text": "一二三四五六七八九十"},
	})
	assert.Equal(t, float64(3), avatarUsage["seconds"])

	audioUsage := callXiaocongDigitalHuman(t, plugin, "extractUsage", map[string]any{
		"model":       "xdh-audio",
		"requestBody": map[string]any{"text": "一二三四五六七八九十"},
	})
	assert.Equal(t, float64(10), audioUsage["characters"])

	imageUsage := callXiaocongDigitalHuman(t, plugin, "extractUsage", map[string]any{
		"model":       "xdh-image",
		"requestBody": map[string]any{"prompt": "一只猫"},
	})
	assert.Equal(t, float64(1), imageUsage["image_count"])

	settled := callXiaocongDigitalHuman(t, plugin, "extractUsageOnComplete", map[string]any{}, map[string]any{}, map[string]any{
		"task_type":       "avatar_video",
		"billing_quantity": 8,
		"input":           map[string]any{"audio_seconds": 8},
	})
	assert.Equal(t, float64(8), settled["seconds"])

	audioSettled := callXiaocongDigitalHuman(t, plugin, "extractUsageOnComplete", map[string]any{}, map[string]any{}, map[string]any{
		"task_type":       "audio",
		"billing_quantity": 42,
	})
	assert.Equal(t, float64(42), audioSettled["characters"])
}

func TestXiaocongDigitalHumanArtifacts(t *testing.T) {
	plugin := loadXiaocongDigitalHumanPlugin(t)

	artifacts, err := plugin.Engine.Call(t.Context(), "listArtifacts", map[string]any{
		"status": "SUCCESS",
		"data": map[string]any{
			"task_type": "avatar_video",
			"video_url": "https://cdn.example/v.mp4",
		},
	})
	require.NoError(t, err)
	encoded, err := common.Marshal(artifacts)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"key":"output","type":"video","mimeType":"video/mp4"}]`, string(encoded))

	content := callXiaocongDigitalHuman(t, plugin, "buildContentRequest", map[string]any{
		"data": map[string]any{
			"task_type": "avatar_video",
			"video_url": "https://cdn.example/v.mp4",
		},
	})
	assert.Equal(t, "https://cdn.example/v.mp4", content["url"])
	assert.Equal(t, true, content["credentialless"])
}

func TestXiaocongDigitalHumanRejectsInvalidChannelKey(t *testing.T) {
	plugin := loadXiaocongDigitalHumanPlugin(t)
	_, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
		"apiKey":        "missing-session",
		"baseUrl":       "http://php.local",
		"model":         "xdh-audio",
		"upstreamModel": "xdh-audio",
		"requestBody":   map[string]any{"text": "hello"},
	})
	require.ErrorContains(t, err, "NiwaAI")
}

func TestXiaocongDigitalHumanDuomiImage(t *testing.T) {
	plugin := loadXiaocongDigitalHumanPlugin(t)

	submit := callXiaocongDigitalHuman(t, plugin, "buildSubmitRequest", map[string]any{
		"apiKey":        "duomi-test-key",
		"baseUrl":       "https://duomiapi.com",
		"model":         "gpt-image-2.5-flare",
		"upstreamModel": "gpt-image-2.5-flare",
		"requestBody": map[string]any{
			"model":  "gpt-image-2.5-flare",
			"prompt": "一只橘色小猫坐在窗边",
			"size":   "1:1",
		},
	})
	assert.Equal(t, "https://duomiapi.com/v1/images/generations?async=true", submit["url"])
	assert.Equal(t, "POST", submit["method"])
	assert.Equal(t, "image", submit["action"])
	headers := submit["headers"].(map[string]any)
	assert.Equal(t, "Bearer duomi-test-key", headers["Authorization"])
	body := submit["body"].(map[string]any)
	assert.Equal(t, "gpt-image-2.5-flare", body["model"])
	assert.Equal(t, "一只橘色小猫坐在窗边", body["prompt"])
	assert.Equal(t, "1:1", body["size"])
	assert.Equal(t, "high", body["quality"])

	parsed := callXiaocongDigitalHuman(t, plugin, "parseSubmitResponse", map[string]any{
		"model":         "gpt-image-2.5-flare",
		"upstreamModel": "gpt-image-2.5-flare",
		"requestBody":   map[string]any{"prompt": "一只橘色小猫坐在窗边"},
	}, map[string]any{
		"body": map[string]any{"id": "task-duomi-1", "state": "pending"},
	})
	assert.Equal(t, "task-duomi-1", parsed["taskId"])

	query := callXiaocongDigitalHuman(t, plugin, "buildQueryRequest", map[string]any{
		"apiKey":  "duomi-test-key",
		"baseUrl": "https://duomiapi.com",
		"model":   "gpt-image-2.5-flare",
		"taskId":  "task-duomi-1",
		"state":   map[string]any{"task_type": "image"},
	})
	assert.Equal(t, "https://duomiapi.com/v1/tasks/task-duomi-1", query["url"])
	assert.Equal(t, "GET", query["method"])

	running := callXiaocongDigitalHuman(t, plugin, "parseTaskResult", map[string]any{
		"model": "gpt-image-2.5-flare",
		"state": map[string]any{"task_type": "image"},
	}, map[string]any{"id": "task-duomi-1", "state": "running", "progress": 40})
	assert.Equal(t, "IN_PROGRESS", running["status"])

	success := callXiaocongDigitalHuman(t, plugin, "parseTaskResult", map[string]any{
		"model": "gpt-image-2.5-flare",
		"state": map[string]any{"task_type": "image"},
	}, map[string]any{
		"id":       "task-duomi-1",
		"state":    "succeeded",
		"progress": 100,
		"data":     map[string]any{"images": []any{map[string]any{"url": "https://cdn.example/cat.png"}}},
	})
	assert.Equal(t, "SUCCESS", success["status"])
	assert.Equal(t, "https://cdn.example/cat.png", success["url"])

	usage := callXiaocongDigitalHuman(t, plugin, "extractUsage", map[string]any{
		"model":       "gpt-image-2.5-flare",
		"requestBody": map[string]any{"prompt": "一只猫"},
	})
	assert.Equal(t, float64(1), usage["image_count"])

	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "decodeRequest"}, map[string]any{
		"protocol":  "openai_image",
		"operation": "generate",
		"model":     "gpt-image-2.5-flare",
		"path":      "/v1/images/generations",
		"method":    "POST",
		"body":      map[string]any{"kind": "json", "value": map[string]any{"model": "gpt-image-2.5-flare", "prompt": "一只猫", "size": "1024x1024"}},
	})
	require.NoError(t, err)
	encoded, err := common.Marshal(decoded)
	require.NoError(t, err)
	var decodedMap map[string]any
	require.NoError(t, common.Unmarshal(encoded, &decodedMap))
	assert.Equal(t, "submit", decodedMap["kind"])
	assert.Equal(t, "text_to_image", decodedMap["action"])
	requestBody := decodedMap["requestBody"].(map[string]any)
	assert.Equal(t, "一只猫", requestBody["prompt"])

	rendered, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "render"}, map[string]any{"model": "gpt-image-2.5-flare"}, map[string]any{
		"task_id":    "task-duomi-1",
		"status":     "SUCCESS",
		"created_at": 1700000000,
		"url":        "https://cdn.example/cat.png",
		"data":       map[string]any{"task_type": "image"},
	})
	require.NoError(t, err)
	renderedEncoded, err := common.Marshal(rendered)
	require.NoError(t, err)
	var renderedMap map[string]any
	require.NoError(t, common.Unmarshal(renderedEncoded, &renderedMap))
	data := renderedMap["data"].([]any)
	require.Len(t, data, 1)
	assert.Equal(t, "https://cdn.example/cat.png", data[0].(map[string]any)["url"])
}

func TestXiaocongDigitalHumanPublicVoiceTTS(t *testing.T) {
	plugin := loadXiaocongDigitalHumanPlugin(t)
	result := callXiaocongDigitalHuman(t, plugin, "buildSubmitRequest", map[string]any{
		"apiKey":        "niwaai|app|secret",
		"baseUrl":       "https://api.niwaai.com",
		"model":         "xdh-audio",
		"upstreamModel": "xdh-audio",
		"requestBody": map[string]any{
			"text": "选砖先问湿了滑不滑。",
		},
	})
	assert.Equal(t, "https://api.niwaai.com/openapi/figure/audioMerge", result["url"])
	body := result["body"].(map[string]any)
	assert.Equal(t, float64(44), body["voice_id"])
	assert.Equal(t, float64(1), body["model_type"])
	assert.Contains(t, body["instruction"], "情绪")
}

func TestXiaocongDigitalHumanCloneKeepsSamplePreview(t *testing.T) {
	plugin := loadXiaocongDigitalHumanPlugin(t)
	parsed := callXiaocongDigitalHuman(t, plugin, "parseSubmitResponse", map[string]any{
		"apiKey":        "niwaai|app|secret",
		"model":         "xdh-avatar-clone",
		"upstreamModel": "xdh-avatar-clone",
		"requestBody": map[string]any{
			"name":       "我的数字人",
			"model_code": "VPro",
			"sample_url": "https://cdn.example/clone-source.mp4",
		},
	}, map[string]any{
		"body": map[string]any{
			"code": 1,
			"data": map[string]any{"model_id": 29837},
		},
	})
	assert.Equal(t, "29837", parsed["taskId"])
	data := parsed["taskData"].(map[string]any)
	assert.Equal(t, "avatar_clone", data["task_type"])
	assert.Equal(t, "https://cdn.example/clone-source.mp4", data["sample_url"])
	assert.Equal(t, "https://cdn.example/clone-source.mp4", data["video_url"])
	immediate := parsed["immediate"].(map[string]any)
	assert.Equal(t, "SUCCESS", immediate["status"])
	assert.Equal(t, "https://cdn.example/clone-source.mp4", immediate["url"])

	artifacts, err := plugin.Engine.Call(t.Context(), "listArtifacts", map[string]any{
		"status": "SUCCESS",
		"data":   data,
	})
	require.NoError(t, err)
	encoded, err := common.Marshal(artifacts)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"key":"output","type":"video","mimeType":"video/mp4"}]`, string(encoded))
}
