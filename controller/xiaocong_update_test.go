package controller

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func xiaocongUpdateTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/xiaocongseek/latest.json", GetXiaocongUpdateManifest)
	r.GET("/xiaocongseek/files/:name", DownloadXiaocongUpdateFile)
	r.GET("/api/xiaocong/updates", ListXiaocongUpdates)
	r.POST("/api/xiaocong/updates/upload", UploadXiaocongUpdate)
	r.POST("/api/xiaocong/updates/publish", PublishXiaocongUpdate)
	r.POST("/api/xiaocong/updates/rollback", RollbackXiaocongUpdate)
	return r
}

func xiaocongUpdateUploadRequest(t *testing.T, version, platform, fileName string, content []byte, notes string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("version", version))
	require.NoError(t, writer.WriteField("platform", platform))
	if notes != "" {
		require.NoError(t, writer.WriteField("notes", notes))
	}
	part, err := writer.CreateFormFile("file", fileName)
	require.NoError(t, err)
	_, err = part.Write(content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	request := httptest.NewRequest(http.MethodPost, "/api/xiaocong/updates/upload", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

func xiaocongUpdateJSONRequest(t *testing.T, method, path string, payload any) *http.Request {
	t.Helper()
	raw, err := common.Marshal(payload)
	require.NoError(t, err)
	request := httptest.NewRequest(method, path, bytes.NewReader(raw))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func TestXiaocongUpdatePublishAndDownload(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(xiaocongUpdateDirEnv, dir)
	t.Setenv(xiaocongUpdatePublicBaseEnv, "https://example.test/xiaocongseek")
	r := xiaocongUpdateTestRouter()

	// 没发布前返回 404 JSON，不能被前端 SPA 兜底成 HTML。
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/xiaocongseek/latest.json", nil))
	assert.Equal(t, http.StatusNotFound, recorder.Code)
	assert.Contains(t, recorder.Header().Get("Content-Type"), "application/json")

	// 扩展名不匹配应被拒绝。
	recorder = httptest.NewRecorder()
	r.ServeHTTP(recorder, xiaocongUpdateUploadRequest(t, "0.2.3", "darwin-arm64", "bad.exe", []byte("x"), ""))
	assert.Equal(t, http.StatusBadRequest, recorder.Code)

	macBytes := []byte("mac-dmg-fixture-content")
	winBytes := []byte("win-exe-fixture-content")
	recorder = httptest.NewRecorder()
	r.ServeHTTP(recorder, xiaocongUpdateUploadRequest(t, "0.2.3-rc.1", "darwin-arm64", "whatever.dmg", macBytes, "测试更新"))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	recorder = httptest.NewRecorder()
	r.ServeHTTP(recorder, xiaocongUpdateUploadRequest(t, "0.2.3-rc.1", "win32-x64", "whatever.exe", winBytes, "测试更新"))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

	recorder = httptest.NewRecorder()
	r.ServeHTTP(recorder, xiaocongUpdateJSONRequest(t, http.MethodPost, "/api/xiaocong/updates/publish", map[string]any{"version": "0.2.3-rc.1"}))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

	recorder = httptest.NewRecorder()
	r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/xiaocongseek/latest.json", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Header().Get("Content-Type"), "application/json")
	var manifest XiaocongUpdateManifest
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &manifest))
	macHash := sha256.Sum256(macBytes)
	winHash := sha256.Sum256(winBytes)
	assert.Equal(t, "0.2.3-rc.1", manifest.Version)
	assert.Equal(t, int64(len(macBytes)), manifest.DmgSizeBytes)
	assert.Equal(t, hex.EncodeToString(macHash[:]), manifest.DmgSHA256)
	assert.Equal(t, int64(len(winBytes)), manifest.ExeSizeBytes)
	assert.Equal(t, hex.EncodeToString(winHash[:]), manifest.ExeSHA256)
	assert.Equal(t, "https://example.test/xiaocongseek/files/xiaocongseek-0.2.3-rc.1-mac-arm64-unsigned.dmg", manifest.DmgURL)
	assert.Equal(t, "https://example.test/xiaocongseek/files/xiaocongseek-0.2.3-rc.1-win-x64-unsigned.exe", manifest.ExeURL)
	assert.Equal(t, hex.EncodeToString(macHash[:]), manifest.Platforms["darwin-arm64"].SHA256)

	// 下载支持 Range（断点续传），且不暴露其他文件。
	downloadPath := "/xiaocongseek/files/xiaocongseek-0.2.3-rc.1-mac-arm64-unsigned.dmg"
	request := httptest.NewRequest(http.MethodGet, downloadPath, nil)
	request.Header.Set("Range", "bytes=0-3")
	recorder = httptest.NewRecorder()
	r.ServeHTTP(recorder, request)
	assert.Equal(t, http.StatusPartialContent, recorder.Code)
	assert.Equal(t, macBytes[:4], recorder.Body.Bytes())
	assert.Equal(t, "attachment", recorder.Header().Get("Content-Disposition")[:10])

	recorder = httptest.NewRecorder()
	r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/xiaocongseek/files/state.json", nil))
	assert.Equal(t, http.StatusNotFound, recorder.Code)

	// 发布第二个版本后再回滚。
	recorder = httptest.NewRecorder()
	r.ServeHTTP(recorder, xiaocongUpdateUploadRequest(t, "0.2.4", "darwin-arm64", "next.dmg", []byte("next-mac"), ""))
	require.Equal(t, http.StatusOK, recorder.Code)
	recorder = httptest.NewRecorder()
	r.ServeHTTP(recorder, xiaocongUpdateJSONRequest(t, http.MethodPost, "/api/xiaocong/updates/publish", map[string]any{"version": "0.2.4"}))
	require.Equal(t, http.StatusOK, recorder.Code)
	recorder = httptest.NewRecorder()
	r.ServeHTTP(recorder, xiaocongUpdateJSONRequest(t, http.MethodPost, "/api/xiaocong/updates/rollback", map[string]any{"version": "0.2.3-rc.1"}))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	recorder = httptest.NewRecorder()
	r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/xiaocongseek/latest.json", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &manifest))
	assert.Equal(t, "0.2.3-rc.1", manifest.Version)

	stateRaw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	require.NoError(t, err)
	var state XiaocongUpdateState
	require.NoError(t, common.Unmarshal(stateRaw, &state))
	assert.Equal(t, "0.2.3-rc.1", state.Current)
	assert.Len(t, state.Releases, 2)
}
