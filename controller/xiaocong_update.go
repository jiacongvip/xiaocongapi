package controller

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

const (
	xiaocongUpdateDirEnv        = "XCY_UPDATE_DIR"
	xiaocongUpdateDefaultDir    = "/data/xiaocongseek-updates"
	xiaocongUpdatePublicBaseEnv = "XCY_UPDATE_PUBLIC_BASE"
	xiaocongUpdateDefaultBase   = "https://xiaocongapi.azheteng.cn/xiaocongseek"
	xiaocongUpdateMaxFileBytes  = int64(2) << 30
)

var xiaocongUpdateVersionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
var xiaocongUpdateFileNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
var xiaocongUpdatePlatforms = map[string]struct {
	ext  string
	slug string
}{
	"darwin-arm64": {ext: ".dmg", slug: "mac-arm64-unsigned"},
	"win32-x64":    {ext: ".exe", slug: "win-x64-unsigned"},
}

type XiaocongUpdateArtifact struct {
	FileName   string `json:"fileName"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
	UploadedAt string `json:"uploadedAt"`
}

type XiaocongUpdateRelease struct {
	Version     string                            `json:"version"`
	Notes       string                            `json:"notes,omitempty"`
	MinVersion  string                            `json:"minVersion,omitempty"`
	PublishedAt string                            `json:"publishedAt,omitempty"`
	Files       map[string]XiaocongUpdateArtifact `json:"files"`
}

type XiaocongUpdateState struct {
	Current  string                  `json:"current,omitempty"`
	Releases []XiaocongUpdateRelease `json:"releases"`
}

type XiaocongUpdatePlatformAsset struct {
	URL      string `json:"url"`
	FileName string `json:"fileName"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

type XiaocongUpdateManifest struct {
	Schema       int                                    `json:"schema"`
	Version      string                                 `json:"version"`
	MinVersion   string                                 `json:"minVersion,omitempty"`
	Notes        string                                 `json:"notes,omitempty"`
	PublishedAt  string                                 `json:"publishedAt,omitempty"`
	Platforms    map[string]XiaocongUpdatePlatformAsset `json:"platforms"`
	DmgURL       string                                 `json:"dmgUrl,omitempty"`
	DmgSizeBytes int64                                  `json:"dmgSizeBytes,omitempty"`
	DmgSHA256    string                                 `json:"dmgSha256,omitempty"`
	ExeURL       string                                 `json:"exeUrl,omitempty"`
	ExeSizeBytes int64                                  `json:"exeSizeBytes,omitempty"`
	ExeSHA256    string                                 `json:"exeSha256,omitempty"`
}

var xiaocongUpdateMu sync.Mutex

func xiaocongUpdateDir() string {
	if dir := strings.TrimSpace(os.Getenv(xiaocongUpdateDirEnv)); dir != "" {
		return dir
	}
	return xiaocongUpdateDefaultDir
}

func xiaocongUpdatePublicBase() string {
	if base := strings.TrimSpace(os.Getenv(xiaocongUpdatePublicBaseEnv)); base != "" {
		return strings.TrimRight(base, "/")
	}
	return xiaocongUpdateDefaultBase
}

func xiaocongUpdateStatePath() string    { return filepath.Join(xiaocongUpdateDir(), "state.json") }
func xiaocongUpdateManifestPath() string { return filepath.Join(xiaocongUpdateDir(), "manifest.json") }
func xiaocongUpdateFilesDir() string     { return filepath.Join(xiaocongUpdateDir(), "files") }

func loadXiaocongUpdateState() (XiaocongUpdateState, error) {
	state := XiaocongUpdateState{Releases: []XiaocongUpdateRelease{}}
	raw, err := os.ReadFile(xiaocongUpdateStatePath())
	if err != nil {
		if os.IsNotExist(err) {
			return state, nil
		}
		return state, err
	}
	if err := common.Unmarshal(raw, &state); err != nil {
		return state, fmt.Errorf("更新状态文件损坏: %w", err)
	}
	if state.Releases == nil {
		state.Releases = []XiaocongUpdateRelease{}
	}
	for i := range state.Releases {
		if state.Releases[i].Files == nil {
			state.Releases[i].Files = map[string]XiaocongUpdateArtifact{}
		}
	}
	return state, nil
}

func saveXiaocongUpdateState(state XiaocongUpdateState) error {
	raw, err := common.Marshal(state)
	if err != nil {
		return err
	}
	return writeXiaocongUpdateFile(xiaocongUpdateStatePath(), raw)
}

func writeXiaocongUpdateFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func buildXiaocongUpdateManifest(release XiaocongUpdateRelease) XiaocongUpdateManifest {
	manifest := XiaocongUpdateManifest{
		Schema:      2,
		Version:     release.Version,
		MinVersion:  release.MinVersion,
		Notes:       release.Notes,
		PublishedAt: release.PublishedAt,
		Platforms:   map[string]XiaocongUpdatePlatformAsset{},
	}
	base := xiaocongUpdatePublicBase()
	for platform, file := range release.Files {
		asset := XiaocongUpdatePlatformAsset{
			URL:      fmt.Sprintf("%s/files/%s", base, file.FileName),
			FileName: file.FileName,
			Size:     file.Size,
			SHA256:   file.SHA256,
		}
		manifest.Platforms[platform] = asset
		switch platform {
		case "darwin-arm64":
			manifest.DmgURL = asset.URL
			manifest.DmgSizeBytes = asset.Size
			manifest.DmgSHA256 = asset.SHA256
		case "win32-x64":
			manifest.ExeURL = asset.URL
			manifest.ExeSizeBytes = asset.Size
			manifest.ExeSHA256 = asset.SHA256
		}
	}
	return manifest
}

func findXiaocongUpdateRelease(state *XiaocongUpdateState, version string) *XiaocongUpdateRelease {
	for i := range state.Releases {
		if state.Releases[i].Version == version {
			return &state.Releases[i]
		}
	}
	return nil
}

func validateXiaocongUpdateVersion(version string) error {
	if version == "" {
		return fmt.Errorf("version 必填")
	}
	if len(version) > 64 || !xiaocongUpdateVersionPattern.MatchString(version) {
		return fmt.Errorf("version 格式无效，应为 semver，例如 0.2.3 或 0.2.3-rc.1")
	}
	return nil
}

func xiaocongUpdateArtifactPath(name string) string {
	return filepath.Join(xiaocongUpdateFilesDir(), name)
}

// GetXiaocongUpdateManifest 返回客户端更新清单；没有发布过版本时返回 404 JSON，不能落到前端首页。
func GetXiaocongUpdateManifest(c *gin.Context) {
	raw, err := os.ReadFile(xiaocongUpdateManifestPath())
	if err != nil {
		if os.IsNotExist(err) {
			c.Header("Cache-Control", "no-cache")
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "no release published"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "读取更新清单失败"})
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "application/json; charset=utf-8", raw)
}

// DownloadXiaocongUpdateFile 下载安装包，支持 Range 与 HEAD。
func DownloadXiaocongUpdateFile(c *gin.Context) {
	name := c.Param("name")
	if name == "" || !xiaocongUpdateFileNamePattern.MatchString(name) || filepath.Base(name) != name {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "file not found"})
		return
	}
	file, err := os.Open(xiaocongUpdateArtifactPath(name))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "file not found"})
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "file not found"})
		return
	}
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(c.Writer, c.Request, name, info.ModTime(), file)
}

// ListXiaocongUpdates 管理员查看已上传与已发布版本。
func ListXiaocongUpdates(c *gin.Context) {
	xiaocongUpdateMu.Lock()
	defer xiaocongUpdateMu.Unlock()
	state, err := loadXiaocongUpdateState()
	if err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage(err.Error()))
		return
	}
	common.ApiSuccess(c, gin.H{"current": state.Current, "releases": state.Releases})
}

// UploadXiaocongUpdate 管理员上传某平台的安装包，落盘时同步计算大小与 SHA-256。
func UploadXiaocongUpdate(c *gin.Context) {
	if err := c.Request.ParseMultipartForm(32 << 20); err != nil {
		common.SysError(common.LogText("xiaocong update upload parse multipart failed: %s", err.Error()))
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("上传表单无效"))
		return
	}
	version := strings.TrimSpace(c.PostForm("version"))
	if err := validateXiaocongUpdateVersion(version); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage(err.Error()))
		return
	}
	platform := strings.TrimSpace(c.PostForm("platform"))
	spec, ok := xiaocongUpdatePlatforms[platform]
	if !ok {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("platform 仅支持 darwin-arm64 或 win32-x64"))
		return
	}
	notes := strings.TrimSpace(c.PostForm("notes"))
	minVersion := strings.TrimSpace(c.PostForm("minVersion"))
	if len(notes) > 4000 {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("notes 过长"))
		return
	}
	if minVersion != "" {
		if err := validateXiaocongUpdateVersion(minVersion); err != nil {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("minVersion 格式无效"))
			return
		}
	}
	header, err := c.FormFile("file")
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("缺少 file 安装包"))
		return
	}
	if header.Size <= 0 || header.Size > xiaocongUpdateMaxFileBytes {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("安装包大小无效或超过 2GB"))
		return
	}
	if !strings.EqualFold(filepath.Ext(header.Filename), spec.ext) {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage(fmt.Sprintf("%s 平台必须上传 %s 文件", platform, spec.ext)))
		return
	}
	fileName := fmt.Sprintf("xiaocongseek-%s-%s%s", version, spec.slug, spec.ext)
	info, err := storeXiaocongUpdateArtifact(header, fileName)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("保存安装包失败: "+err.Error()))
		return
	}

	xiaocongUpdateMu.Lock()
	defer xiaocongUpdateMu.Unlock()
	state, err := loadXiaocongUpdateState()
	if err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage(err.Error()))
		return
	}
	release := findXiaocongUpdateRelease(&state, version)
	if release == nil {
		state.Releases = append(state.Releases, XiaocongUpdateRelease{Version: version, Files: map[string]XiaocongUpdateArtifact{}})
		release = &state.Releases[len(state.Releases)-1]
	}
	if notes != "" || release.Notes == "" {
		release.Notes = notes
	}
	if minVersion != "" {
		release.MinVersion = minVersion
	}
	release.Files[platform] = info
	if err := saveXiaocongUpdateState(state); err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("保存更新状态失败: "+err.Error()))
		return
	}
	common.ApiSuccess(c, gin.H{"release": release, "current": state.Current})
}

func storeXiaocongUpdateArtifact(header *multipart.FileHeader, fileName string) (XiaocongUpdateArtifact, error) {
	src, err := header.Open()
	if err != nil {
		return XiaocongUpdateArtifact{}, err
	}
	defer src.Close()
	dir := xiaocongUpdateFilesDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return XiaocongUpdateArtifact{}, err
	}
	tmp, err := os.CreateTemp(dir, ".upload-*.part")
	if err != nil {
		return XiaocongUpdateArtifact{}, err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(src, xiaocongUpdateMaxFileBytes+1))
	if err != nil {
		cleanup()
		return XiaocongUpdateArtifact{}, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return XiaocongUpdateArtifact{}, err
	}
	if written <= 0 || written > xiaocongUpdateMaxFileBytes {
		_ = os.Remove(tmpPath)
		return XiaocongUpdateArtifact{}, fmt.Errorf("安装包大小无效")
	}
	finalPath := xiaocongUpdateArtifactPath(fileName)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return XiaocongUpdateArtifact{}, err
	}
	return XiaocongUpdateArtifact{
		FileName:   fileName,
		Size:       written,
		SHA256:     hex.EncodeToString(hash.Sum(nil)),
		UploadedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

type xiaocongUpdatePublishRequest struct {
	Version    string  `json:"version"`
	Notes      *string `json:"notes,omitempty"`
	MinVersion *string `json:"minVersion,omitempty"`
}

// PublishXiaocongUpdate 原子切换 latest.json 到指定已上传版本。
func PublishXiaocongUpdate(c *gin.Context) {
	var request xiaocongUpdatePublishRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("请求参数无效"))
		return
	}
	request.Version = strings.TrimSpace(request.Version)
	if err := validateXiaocongUpdateVersion(request.Version); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage(err.Error()))
		return
	}
	xiaocongUpdateMu.Lock()
	defer xiaocongUpdateMu.Unlock()
	state, err := loadXiaocongUpdateState()
	if err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage(err.Error()))
		return
	}
	release := findXiaocongUpdateRelease(&state, request.Version)
	if release == nil {
		common.ApiErrorStatus(c, http.StatusNotFound, common.NewMessage("该版本还没有上传安装包"))
		return
	}
	if len(release.Files) == 0 {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("该版本还没有可发布的安装包"))
		return
	}
	for _, file := range release.Files {
		if info, err := os.Stat(xiaocongUpdateArtifactPath(file.FileName)); err != nil || info.IsDir() || info.Size() != file.Size {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("安装包文件缺失或大小不一致，请重新上传"))
			return
		}
	}
	if request.Notes != nil {
		notes := strings.TrimSpace(*request.Notes)
		if len(notes) > 4000 {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("notes 过长"))
			return
		}
		release.Notes = notes
	}
	if request.MinVersion != nil {
		minVersion := strings.TrimSpace(*request.MinVersion)
		if minVersion != "" {
			if err := validateXiaocongUpdateVersion(minVersion); err != nil {
				common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("minVersion 格式无效"))
				return
			}
		}
		release.MinVersion = minVersion
	}
	release.PublishedAt = time.Now().UTC().Format(time.RFC3339)
	manifest := buildXiaocongUpdateManifest(*release)
	raw, err := common.Marshal(manifest)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("生成更新清单失败"))
		return
	}
	if err := writeXiaocongUpdateFile(xiaocongUpdateManifestPath(), raw); err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("发布更新清单失败: "+err.Error()))
		return
	}
	state.Current = release.Version
	if err := saveXiaocongUpdateState(state); err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("保存更新状态失败: "+err.Error()))
		return
	}
	common.ApiSuccess(c, manifest)
}

type xiaocongUpdateRollbackRequest struct {
	Version string `json:"version"`
}

// RollbackXiaocongUpdate 回滚 latest.json 到历史版本。
func RollbackXiaocongUpdate(c *gin.Context) {
	var request xiaocongUpdateRollbackRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("请求参数无效"))
		return
	}
	request.Version = strings.TrimSpace(request.Version)
	if err := validateXiaocongUpdateVersion(request.Version); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage(err.Error()))
		return
	}
	xiaocongUpdateMu.Lock()
	defer xiaocongUpdateMu.Unlock()
	state, err := loadXiaocongUpdateState()
	if err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage(err.Error()))
		return
	}
	release := findXiaocongUpdateRelease(&state, request.Version)
	if release == nil || len(release.Files) == 0 {
		common.ApiErrorStatus(c, http.StatusNotFound, common.NewMessage("找不到可回滚的版本"))
		return
	}
	for platform, file := range release.Files {
		if _, ok := xiaocongUpdatePlatforms[platform]; !ok {
			continue
		}
		if info, err := os.Stat(xiaocongUpdateArtifactPath(file.FileName)); err != nil || info.IsDir() || info.Size() != file.Size {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("历史安装包文件缺失或已损坏: "+file.FileName))
			return
		}
	}
	release.PublishedAt = time.Now().UTC().Format(time.RFC3339)
	manifest := buildXiaocongUpdateManifest(*release)
	raw, err := common.Marshal(manifest)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("生成更新清单失败"))
		return
	}
	if err := writeXiaocongUpdateFile(xiaocongUpdateManifestPath(), raw); err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("回滚更新清单失败: "+err.Error()))
		return
	}
	state.Current = release.Version
	if err := saveXiaocongUpdateState(state); err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("保存更新状态失败: "+err.Error()))
		return
	}
	common.ApiSuccess(c, manifest)
}
