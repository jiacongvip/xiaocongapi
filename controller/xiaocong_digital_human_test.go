package controller

import (
    "testing"

    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

func TestXiaocongAvatarFromNiwaaiKeepsSampleURL(t *testing.T) {
    avatar := xiaocongAvatarFromNiwaai(map[string]any{
        "id":            29837,
        "name":          "1",
        "platform_name": "VPro高清版数字人",
        "video_oss_url": "https://cdn.example/clone-source.mp4",
        "video_cover":   "",
    })
    require.NotNil(t, avatar)
    assert.Equal(t, "29837", avatar["model_id"])
    assert.Equal(t, "1", avatar["name"])
    assert.Equal(t, "VPro", avatar["model_code"])
    assert.Equal(t, "https://cdn.example/clone-source.mp4", avatar["sample_url"])
}

func TestXiaocongTTSModelType(t *testing.T) {
	assert.Equal(t, 1, xiaocongTTSModelType("44", 0))
	assert.Equal(t, 1, xiaocongTTSModelType("5", 0))
	assert.Equal(t, 2, xiaocongTTSModelType("4723", 0))
	assert.Equal(t, 2, xiaocongTTSModelType("44", 2))
	assert.Equal(t, "44", xiaocongResolveVoiceID("热心老板"))
	assert.Equal(t, "60", xiaocongResolveVoiceID("避坑提醒"))
	assert.True(t, xiaocongIsPublicVoice("44"))
	assert.False(t, xiaocongIsPublicVoice("4723"))
	assert.Equal(t, 5, niwaaiVoiceIDValue("5"))
	assert.Equal(t, "", niwaaiTrim(nil))
}

func TestSplitXiaocongNiwaaiKey(t *testing.T) {
    appID, secret, err := splitXiaocongNiwaaiKey("niwaai|app|secret")
    require.NoError(t, err)
    assert.Equal(t, "app", appID)
    assert.Equal(t, "secret", secret)
    for _, key := range []string{"", "62|session", "niwaai|", "niwaai|app|"} {
        _, _, err := splitXiaocongNiwaaiKey(key)
        assert.Error(t, err, key)
    }
}
