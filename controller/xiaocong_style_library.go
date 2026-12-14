package controller

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

// StyleLibrary 是造型工作台共用的「公共场景库 / 公共服装套装库」。
// 管理员在小葱 API 后台（/api/xiaocong/style-library）维护，
// 工作台通过 /v1/xiaocong/style-library 只读取用；企业自己的素材仍放在工作台素材柜里。
const styleLibraryOptionKey = "XiaocongStyleLibrary"

const (
	styleLibraryMaxItems  = 80
	styleLibraryMaxBytes  = 20 << 20
	styleLibraryKeyPrefix = "style-library"
)

type StyleLibraryItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

type StyleLibrary struct {
	Scenes  []StyleLibraryItem `json:"scenes"`
	Outfits []StyleLibraryItem `json:"outfits"`
}

func readStyleLibrary() StyleLibrary {
	library := StyleLibrary{Scenes: []StyleLibraryItem{}, Outfits: []StyleLibraryItem{}}
	common.OptionMapRWMutex.RLock()
	raw := strings.TrimSpace(common.OptionMap[styleLibraryOptionKey])
	common.OptionMapRWMutex.RUnlock()
	if raw == "" {
		return library
	}
	var parsed StyleLibrary
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return library
	}
	if parsed.Scenes != nil {
		library.Scenes = parsed.Scenes
	}
	if parsed.Outfits != nil {
		library.Outfits = parsed.Outfits
	}
	return library
}

// GetXiaocongStyleLibrary 返回公共库清单，管理端与工作台共用。
func GetXiaocongStyleLibrary(c *gin.Context) {
	common.ApiSuccess(c, readStyleLibrary())
}

// UpdateXiaocongStyleLibrary 整份保存公共库（管理员操作）。
func UpdateXiaocongStyleLibrary(c *gin.Context) {
	var request StyleLibrary
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	next := StyleLibrary{
		Scenes:  cleanStyleLibraryItems(request.Scenes),
		Outfits: cleanStyleLibraryItems(request.Outfits),
	}
	payload, err := json.Marshal(next)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.UpdateOption(styleLibraryOptionKey, string(payload)); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, next)
}

func cleanStyleLibraryItems(items []StyleLibraryItem) []StyleLibraryItem {
	out := make([]StyleLibraryItem, 0, len(items))
	for _, item := range items {
		name := strings.TrimSpace(item.Name)
		url := strings.TrimSpace(item.URL)
		if url == "" {
			continue
		}
		if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
			continue
		}
		if len(out) >= styleLibraryMaxItems {
			break
		}
		id := strings.TrimSpace(item.ID)
		if id == "" {
			id = fmt.Sprintf("lib-%d-%d", time.Now().Unix(), len(out))
		}
		if name == "" {
			name = fmt.Sprintf("素材 %d", len(out)+1)
		}
		out = append(out, StyleLibraryItem{ID: id, Name: name, URL: url})
	}
	return out
}

// UploadXiaocongStyleImage 把管理员选的场景图 / 服装套装图传到七牛，返回公网地址。
func UploadXiaocongStyleImage(c *gin.Context) {
	config := system_setting.GetQiniuConfig()
	if !config.Configured() {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"success": false,
			"error":   "七牛云存储尚未配置",
		})
		return
	}
	contentType := strings.TrimSpace(strings.Split(c.GetHeader("Content-Type"), ";")[0])
	if !strings.HasPrefix(contentType, "image/") {
		common.ApiErrorStatus(c, http.StatusUnsupportedMediaType, common.NewMessage("只支持图片文件"))
		return
	}
	filename := "style"
	if raw := strings.TrimSpace(c.GetHeader("X-File-Name")); raw != "" {
		// 浏览器 header 只能放 ASCII，前端会把中文文件名 encodeURIComponent 后再发
		if decoded, err := url.QueryUnescape(raw); err == nil && strings.TrimSpace(decoded) != "" {
			filename = strings.TrimSpace(decoded)
		} else {
			filename = raw
		}
	}
	data, err := io.ReadAll(io.LimitReader(c.Request.Body, styleLibraryMaxBytes+1))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if len(data) == 0 {
		common.ApiErrorMsg(c, "文件为空")
		return
	}
	if len(data) > styleLibraryMaxBytes {
		common.ApiErrorStatus(c, http.StatusRequestEntityTooLarge, common.NewMessage("图片不能超过 20 MB"))
		return
	}
	result, err := service.UploadToQiniuIn(c.Request.Context(), config, styleLibraryKeyPrefix, filename, contentType, data)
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
