package service

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQiniuUploadTokenEncodesBucketPolicy(t *testing.T) {
	config := system_setting.QiniuConfig{AccessKey: "ak", SecretKey: "sk", Bucket: "media"}
	token := qiniuUploadToken(config, time.Unix(1794000000, 0))
	parts := strings.Split(token, ":")
	require.Len(t, parts, 3)
	assert.Equal(t, "ak", parts[0])

	policy, err := base64.URLEncoding.DecodeString(parts[2])
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, common.Unmarshal(policy, &decoded))
	assert.Equal(t, "media", decoded["scope"])
	assert.Equal(t, float64(1794000000), decoded["deadline"])
}

func TestUploadToQiniuPublishesFile(t *testing.T) {
	var gotToken, gotKey, gotContent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseMultipartForm(1<<20))
		gotToken = r.FormValue("token")
		gotKey = r.FormValue("key")
		file, _, err := r.FormFile("file")
		require.NoError(t, err)
		defer file.Close()
		buf := new(strings.Builder)
		_, err = buf.ReadFrom(file)
		require.NoError(t, err)
		gotContent = buf.String()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"key":"` + gotKey + `","hash":"h"}`))
	}))
	defer server.Close()

	config := system_setting.QiniuConfig{
		AccessKey: "ak", SecretKey: "sk", Bucket: "media",
		PublicURL: "https://cdn.example.com", UploadHost: server.URL,
	}
	result, err := UploadToQiniu(context.Background(), config, "sample.mp4", "video/mp4", []byte("bytes"))
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(gotToken, "ak:"))
	assert.True(t, strings.HasPrefix(gotKey, "digital-human/"))
	assert.True(t, strings.HasSuffix(gotKey, ".mp4"))
	assert.Equal(t, "bytes", gotContent)
	assert.Equal(t, "https://cdn.example.com/"+gotKey, result.URL)
}

func TestUploadToQiniuSurfacesUpstreamFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad token"}`))
	}))
	defer server.Close()

	config := system_setting.QiniuConfig{
		AccessKey: "ak", SecretKey: "sk", Bucket: "media",
		PublicURL: "https://cdn.example.com", UploadHost: server.URL,
	}
	_, err := UploadToQiniu(context.Background(), config, "a.mp3", "audio/mpeg", []byte("x"))
	require.ErrorContains(t, err, "bad token")
}

func TestValidateQiniuConfigRejectsIncompleteSettings(t *testing.T) {
	require.Error(t, system_setting.ValidateQiniuConfig(system_setting.QiniuConfig{Bucket: "media", PublicURL: "https://cdn.example.com"}))
	require.Error(t, system_setting.ValidateQiniuConfig(system_setting.QiniuConfig{AccessKey: "ak", SecretKey: "sk", Bucket: "media", PublicURL: "ftp://cdn.example.com"}))
	require.NoError(t, system_setting.ValidateQiniuConfig(system_setting.QiniuConfig{AccessKey: "ak", SecretKey: "sk", Bucket: "media", PublicURL: "https://cdn.example.com"}))
}
