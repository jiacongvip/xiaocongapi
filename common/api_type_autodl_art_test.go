package common

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/stretchr/testify/assert"
)

// AutoDL.Art 的大模型 API 兼容 OpenAI 协议，必须显式映射到 APITypeOpenAI。
// 不能依赖 ChannelType2APIType 的兜底分支：兜底返回 ok=false，
// 会导致 /api/model 里该渠道的模型列表拿不到。
func TestAutoDLArtChannelMapsToOpenAI(t *testing.T) {
	apiType, ok := ChannelType2APIType(constant.ChannelTypeAutoDLArt)
	assert.Equal(t, constant.APITypeOpenAI, apiType)
	assert.True(t, ok)
}

// 网关转发时会自己拼 /v1/chat/completions、拉模型时拼 /v1/models，
// 所以内置 Base URL 必须是站点的 /api 根，不能写成 /api/v1。
func TestAutoDLArtChannelBaseURLHasNoVersionSuffix(t *testing.T) {
	assert.Equal(
		t,
		"https://www.autodl.art/api",
		constant.GetChannelBaseURL(constant.ChannelTypeAutoDLArt),
	)
}
