package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

// QiniuUploadResult describes one published object.
type QiniuUploadResult struct {
	URL  string
	Key  string
	Size int
}

// UploadToQiniu publishes media bytes to the configured Qiniu bucket and
// returns the public URL an upstream vendor can download.
func UploadToQiniu(ctx context.Context, config system_setting.QiniuConfig, filename, contentType string, data []byte) (*QiniuUploadResult, error) {
	return UploadToQiniuIn(ctx, config, "digital-human", filename, contentType, data)
}

// UploadToQiniuIn 与 UploadToQiniu 相同，只是对象 key 的前缀由调用方决定
// （例如公共造型库素材放 style-library/ 下，便于单独配生命周期清理）。
func UploadToQiniuIn(ctx context.Context, config system_setting.QiniuConfig, prefix, filename, contentType string, data []byte) (*QiniuUploadResult, error) {
	if err := system_setting.ValidateQiniuConfig(config); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("文件为空")
	}
	if prefix == "" {
		prefix = "digital-human"
	}
	key := qiniuObjectKeyWithPrefix(prefix, filename, contentType)
	token := qiniuUploadToken(config, time.Now().Add(time.Hour))

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("token", token); err != nil {
		return nil, fmt.Errorf("encode Qiniu token: %w", err)
	}
	if err := writer.WriteField("key", key); err != nil {
		return nil, fmt.Errorf("encode Qiniu key: %w", err)
	}
	part, err := writer.CreateFormFile("file", filepath.Base(filename))
	if err != nil {
		return nil, fmt.Errorf("encode Qiniu file: %w", err)
	}
	if _, err = part.Write(data); err != nil {
		return nil, fmt.Errorf("encode Qiniu file: %w", err)
	}
	if err = writer.Close(); err != nil {
		return nil, fmt.Errorf("encode Qiniu request: %w", err)
	}

	uploadHost := config.UploadHost
	if uploadHost == "" {
		uploadHost = system_setting.DefaultQiniuUploadHost
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadHost, &body)
	if err != nil {
		return nil, fmt.Errorf("build Qiniu request: %w", err)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 120 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("Qiniu upload failed: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read Qiniu response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("Qiniu upload failed (HTTP %d): %s", response.StatusCode, qiniuErrorText(raw))
	}
	var envelope struct {
		Key string `json:"key"`
	}
	if err = common.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("decode Qiniu response: %w", err)
	}
	if strings.TrimSpace(envelope.Key) == "" {
		envelope.Key = key
	}
	return &QiniuUploadResult{
		URL:  config.PublicURL + "/" + strings.TrimLeft(envelope.Key, "/"),
		Key:  envelope.Key,
		Size: len(data),
	}, nil
}

func qiniuUploadToken(config system_setting.QiniuConfig, expires time.Time) string {
	policy, _ := common.Marshal(map[string]any{
		"scope":    config.Bucket,
		"deadline": expires.Unix(),
	})
	encodedPolicy := base64.URLEncoding.EncodeToString(policy)
	mac := hmac.New(sha1.New, []byte(config.SecretKey))
	_, _ = mac.Write([]byte(encodedPolicy))
	encodedSign := base64.URLEncoding.EncodeToString(mac.Sum(nil))
	return config.AccessKey + ":" + encodedSign + ":" + encodedPolicy
}

func qiniuObjectKey(filename, contentType string) string {
	return qiniuObjectKeyWithPrefix("digital-human", filename, contentType)
}

func qiniuObjectKeyWithPrefix(prefix, filename, contentType string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	if len(ext) < 2 || len(ext) > 5 {
		switch {
		case strings.HasPrefix(contentType, "video/"):
			ext = "mp4"
		case strings.HasPrefix(contentType, "audio/"):
			ext = "mp3"
		case strings.HasPrefix(contentType, "image/"):
			ext = "jpg"
		default:
			ext = "bin"
		}
	}
	date := time.Now().Format("2006/01/02")
	return fmt.Sprintf("%s/%s/%s.%s", prefix, date, randomHex(16), ext)
}

func randomHex(size int) string {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func qiniuErrorText(raw []byte) string {
	text := strings.TrimSpace(string(raw))
	if len(text) > 200 {
		text = text[:200]
	}
	return text
}
