package controller

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// 站点 Logo 上传：管理员在「系统设置 → 站点设置 → 站点信息」上传图片，
// 文件落盘到 /data/branding，并把公网地址写入 Logo 选项，控制台与登录页即时生效。
const (
	xiaocongBrandingDirEnv       = "XCY_BRANDING_DIR"
	xiaocongBrandingDefaultDir   = "/data/branding"
	xiaocongBrandingMaxLogoBytes = int64(10) << 20 // 10 MB
)

var xiaocongBrandingLogoNamePattern = regexp.MustCompile(`^logo-[0-9]+-[a-f0-9]+\.(png|jpg|jpeg|webp|gif)$`)

func xiaocongBrandingDir() string {
	if dir := strings.TrimSpace(os.Getenv(xiaocongBrandingDirEnv)); dir != "" {
		return dir
	}
	return xiaocongBrandingDefaultDir
}

// xiaocongBrandingPublicBase returns the public base ending with /xiaocongseek,
// derived from the request host so both the public domain and local dev work.
func xiaocongBrandingPublicBase(c *gin.Context) string {
	if base := strings.TrimSpace(os.Getenv("XCY_BRANDING_PUBLIC_BASE")); base != "" {
		return strings.TrimRight(base, "/")
	}
	host := strings.TrimSpace(c.Request.Host)
	if host != "" {
		if strings.HasPrefix(host, "localhost") || strings.HasPrefix(host, "127.0.0.1") {
			return "http://" + host + "/xiaocongseek"
		}
		scheme := "http"
		if proto := strings.TrimSpace(strings.Split(c.GetHeader("X-Forwarded-Proto"), ",")[0]); proto != "" {
			scheme = proto
		} else if c.Request.TLS != nil {
			scheme = "https"
		}
		return scheme + "://" + host + "/xiaocongseek"
	}
	return strings.TrimRight(xiaocongUpdatePublicBase(), "/")
}

func xiaocongBrandingLogoType(data []byte) (ext string, mediaType string, ok bool) {
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return ".webp", "image/webp", true
	}
	switch http.DetectContentType(data) {
	case "image/png":
		return ".png", "image/png", true
	case "image/jpeg":
		return ".jpg", "image/jpeg", true
	case "image/gif":
		return ".gif", "image/gif", true
	}
	return "", "", false
}

// UploadXiaocongBrandingLogo 接收原始图片字节（png/jpg/webp/gif），保存并写入 Logo 选项。
func UploadXiaocongBrandingLogo(c *gin.Context) {
	data, err := io.ReadAll(io.LimitReader(c.Request.Body, xiaocongBrandingMaxLogoBytes+1))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if len(data) == 0 {
		common.ApiErrorMsg(c, "请选择要上传的 Logo 图片")
		return
	}
	if int64(len(data)) > xiaocongBrandingMaxLogoBytes {
		common.ApiErrorStatus(c, http.StatusRequestEntityTooLarge, common.NewMessage("Logo 图片不能超过 10 MB"))
		return
	}
	ext, mediaType, ok := xiaocongBrandingLogoType(data)
	if !ok {
		common.ApiErrorMsg(c, "仅支持 PNG / JPG / WebP / GIF 格式的 Logo 图片")
		return
	}
	dir := xiaocongBrandingDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		common.ApiError(c, err)
		return
	}
	random := make([]byte, 4)
	if _, err := rand.Read(random); err != nil {
		common.ApiError(c, err)
		return
	}
	name := fmt.Sprintf("logo-%d-%s%s", time.Now().UnixMilli(), hex.EncodeToString(random), ext)
	target := filepath.Join(dir, name)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		common.ApiError(c, err)
		return
	}
	publicURL := xiaocongBrandingPublicBase(c) + "/branding/logo/" + name
	if err := model.UpdateOption("Logo", publicURL); err != nil {
		_ = os.Remove(target)
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"url":         publicURL,
		"fileName":    name,
		"size":        len(data),
		"contentType": mediaType,
	})
}

// ResetXiaocongBrandingLogo 清空 Logo 选项，恢复前端默认标识。
func ResetXiaocongBrandingLogo(c *gin.Context) {
	if err := model.UpdateOption("Logo", ""); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"url": ""})
}

// GetXiaocongBrandingLogo 公网读取已上传的站点 Logo（文件名带时间戳与随机串，可长期缓存）。
func GetXiaocongBrandingLogo(c *gin.Context) {
	name := strings.TrimSpace(c.Param("name"))
	if !xiaocongBrandingLogoNamePattern.MatchString(name) {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	data, err := os.ReadFile(filepath.Join(xiaocongBrandingDir(), name))
	if err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	_, mediaType, ok := xiaocongBrandingLogoType(data)
	if !ok {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, mediaType, data)
}