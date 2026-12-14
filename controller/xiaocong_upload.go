package controller

import (
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

const xiaocongUploadMaxBytes = 200 << 20

// UploadXiaocongMedia publishes a local file to the configured Qiniu bucket so
// a digital-human vendor can download it by public URL.
func UploadXiaocongMedia(c *gin.Context) {
	config := system_setting.GetQiniuConfig()
	if !config.Configured() {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"success": false,
			"error":   "七牛云存储尚未配置",
		})
		return
	}
	contentType := strings.TrimSpace(strings.Split(c.GetHeader("Content-Type"), ";")[0])
	if !strings.HasPrefix(contentType, "video/") && !strings.HasPrefix(contentType, "audio/") && !strings.HasPrefix(contentType, "image/") {
		common.ApiErrorStatus(c, http.StatusUnsupportedMediaType, common.NewMessage("只支持视频、音频或图片文件"))
		return
	}
	filename := "material"
	if raw := c.GetHeader("X-File-Name"); raw != "" {
		if decoded, err := url.QueryUnescape(raw); err == nil && decoded != "" {
			filename = decoded
		}
	}
	data, err := io.ReadAll(io.LimitReader(c.Request.Body, xiaocongUploadMaxBytes+1))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if len(data) == 0 {
		common.ApiErrorMsg(c, "文件为空")
		return
	}
	if len(data) > xiaocongUploadMaxBytes {
		common.ApiErrorStatus(c, http.StatusRequestEntityTooLarge, common.NewMessage("文件不能超过 200 MB"))
		return
	}
	result, err := service.UploadToQiniu(c.Request.Context(), config, filename, contentType, data)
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

// GetXiaocongUploadStatus reports whether media publishing is configured.
func GetXiaocongUploadStatus(c *gin.Context) {
	config := system_setting.GetQiniuConfig()
	host := ""
	if parsed, err := url.Parse(config.PublicURL); err == nil {
		host = parsed.Host
	}
	common.ApiSuccess(c, gin.H{"configured": config.Configured(), "host": host})
}

// GetQiniuSettings returns the stored bucket settings without secrets.
func GetQiniuSettings(c *gin.Context) {
	config := system_setting.GetQiniuConfig()
	accessKey := config.AccessKey
	if len(accessKey) > 4 {
		accessKey = "••••" + accessKey[len(accessKey)-4:]
	}
	common.ApiSuccess(c, gin.H{
		"configured": config.Configured(),
		"accessKey":  accessKey,
		"hasSecret":  config.SecretKey != "",
		"bucket":     config.Bucket,
		"publicUrl":  config.PublicURL,
		"uploadHost": config.UploadHost,
	})
}

// UpdateQiniuSettings stores the bucket credentials. An empty secret keeps the
// stored one so the settings page can be saved without re-entering it.
func UpdateQiniuSettings(c *gin.Context) {
	var request struct {
		AccessKey  string `json:"accessKey"`
		SecretKey  string `json:"secretKey"`
		Bucket     string `json:"bucket"`
		PublicURL  string `json:"publicUrl"`
		UploadHost string `json:"uploadHost"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	current := system_setting.GetQiniuConfig()
	next := system_setting.QiniuConfig{
		AccessKey:  strings.TrimSpace(request.AccessKey),
		SecretKey:  strings.TrimSpace(request.SecretKey),
		Bucket:     strings.TrimSpace(request.Bucket),
		PublicURL:  strings.TrimRight(strings.TrimSpace(request.PublicURL), "/"),
		UploadHost: strings.TrimRight(strings.TrimSpace(request.UploadHost), "/"),
	}
	if next.AccessKey == "" {
		next.AccessKey = current.AccessKey
	}
	if next.SecretKey == "" {
		next.SecretKey = current.SecretKey
	}
	if err := system_setting.ValidateQiniuConfig(next); err != nil {
		common.ApiError(c, err)
		return
	}
	values := map[string]string{
		system_setting.QiniuAccessKeyOptionKey:  next.AccessKey,
		system_setting.QiniuSecretKeyOptionKey:  next.SecretKey,
		system_setting.QiniuBucketOptionKey:     next.Bucket,
		system_setting.QiniuPublicURLKey:        next.PublicURL,
		system_setting.QiniuUploadHostOptionKey: next.UploadHost,
	}
	for key, value := range values {
		if err := model.UpdateOption(key, value); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	common.ApiSuccess(c, gin.H{"configured": true})
}
