package system_setting

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// Qiniu option keys persist the bucket credentials in the options table, so an
// administrator can set them through /api/xiaocong/qiniu without a restart.
const (
	QiniuAccessKeyOptionKey  = "XiaocongQiniuAccessKey"
	QiniuSecretKeyOptionKey  = "XiaocongQiniuSecretKey"
	QiniuBucketOptionKey     = "XiaocongQiniuBucket"
	QiniuPublicURLKey        = "XiaocongQiniuPublicURL"
	QiniuUploadHostOptionKey = "XiaocongQiniuUploadHost"
)

const (
	QiniuAccessKeyEnv  = "XIAOCONG_QINIU_ACCESS_KEY"
	QiniuSecretKeyEnv  = "XIAOCONG_QINIU_SECRET_KEY"
	QiniuBucketEnv     = "XIAOCONG_QINIU_BUCKET"
	QiniuPublicURLEnv  = "XIAOCONG_QINIU_PUBLIC_URL"
	QiniuUploadHostEnv = "XIAOCONG_QINIU_UPLOAD_HOST"

	DefaultQiniuUploadHost = "https://upload.qiniup.com"
)

// QiniuConfig holds the Qiniu Kodo credentials used to publish user media that
// an upstream vendor must download by public URL.
type QiniuConfig struct {
	AccessKey  string
	SecretKey  string
	Bucket     string
	PublicURL  string
	UploadHost string
}

// Configured reports whether every field needed to sign and upload is present.
func (config QiniuConfig) Configured() bool {
	return config.AccessKey != "" && config.SecretKey != "" && config.Bucket != "" && config.PublicURL != ""
}

// GetQiniuConfig reads environment variables first, then the persisted options.
// Environment values let a deployment pin credentials; stored options let an
// administrator change them at runtime.
func GetQiniuConfig() QiniuConfig {
	return QiniuConfig{
		AccessKey:  qiniuValue(QiniuAccessKeyEnv, QiniuAccessKeyOptionKey),
		SecretKey:  qiniuValue(QiniuSecretKeyEnv, QiniuSecretKeyOptionKey),
		Bucket:     qiniuValue(QiniuBucketEnv, QiniuBucketOptionKey),
		PublicURL:  strings.TrimRight(qiniuValue(QiniuPublicURLEnv, QiniuPublicURLKey), "/"),
		UploadHost: strings.TrimRight(qiniuValue(QiniuUploadHostEnv, QiniuUploadHostOptionKey), "/"),
	}
}

func qiniuValue(envKey, optionKey string) string {
	if value := strings.TrimSpace(common.GetEnvOrDefaultString(envKey, "")); value != "" {
		return value
	}
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return strings.TrimSpace(common.OptionMap[optionKey])
}

// ValidateQiniuConfig performs syntax checks only. It never contacts Qiniu.
func ValidateQiniuConfig(config QiniuConfig) error {
	if config.AccessKey == "" || config.SecretKey == "" {
		return fmt.Errorf("AccessKey 和 SecretKey 不能为空")
	}
	if config.Bucket == "" {
		return fmt.Errorf("Bucket 不能为空")
	}
	for _, item := range []struct{ label, value string }{
		{"公网访问域名", config.PublicURL},
	} {
		parsed, err := url.Parse(item.value)
		if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Errorf("%s必须是无凭据的 HTTP(S) 地址", item.label)
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return fmt.Errorf("%s必须使用 http 或 https", item.label)
		}
	}
	if config.UploadHost != "" {
		parsed, err := url.Parse(config.UploadHost)
		if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Errorf("上传地址必须是无凭据的 HTTP(S) 地址")
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return fmt.Errorf("上传地址必须使用 http 或 https")
		}
	}
	return nil
}
