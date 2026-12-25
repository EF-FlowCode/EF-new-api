package controller

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// The key status list identifies keys without ever returning a whole one.
func TestMultiKeyStatusNeverReturnsShortKeys(t *testing.T) {
	setupChannelCreateTest(t)
	keys := []string{"k1", "short-key1", "elevenchars", "密钥密钥密钥", "sk-1234567890abcdefghijklmnopqrstuvwxyz0123"}
	channel := &model.Channel{Name: "multi", Type: constant.ChannelTypeOpenAI, Key: strings.Join(keys, "\n"), Models: "m", Group: "default",
		ChannelInfo: model.ChannelInfo{IsMultiKey: true, MultiKeySize: len(keys)}}
	require.NoError(t, channel.Insert())

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/channel/multi_key/manage",
		strings.NewReader(`{"action":"get_key_status","channel_id":`+strconv.Itoa(channel.Id)+`}`))
	c.Request.Header.Set("Content-Type", "application/json")
	ManageMultiKeys(c)

	var result struct {
		Success bool `json:"success"`
		Data    struct {
			Keys []KeyStatus `json:"keys"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &result))
	require.True(t, result.Success, recorder.Body.String())
	require.Len(t, result.Data.Keys, len(keys))
	for i, status := range result.Data.Keys[:4] {
		require.Equal(t, "****", status.KeyPreview, keys[i])
	}
	require.Equal(t, "sk-1234567...", result.Data.Keys[4].KeyPreview, "a long key keeps its identifying prefix")
}

// Channel names are visible to every administrator, so the batch-add prefix
// follows the same rule.
func TestBatchAddKeyPrefixNeverExposesShortKeys(t *testing.T) {
	rootID := setupChannelCreateTest(t)
	const longKey = "sk-1234567890abcdefghijklmnopqrstuvwxyz0123"
	request, err := common.Marshal(AddChannelRequest{Mode: "batch", BatchAddSetKeyPrefix2Name: true,
		Channel: &model.Channel{Name: "batch", Type: constant.ChannelTypeOpenAI, Key: "tiny-1\nninechars\n" + longKey, Models: "m", Group: "default"}})
	require.NoError(t, err)
	response := postAddChannel(t, rootID, common.RoleRootUser, string(request))
	require.Contains(t, response.Body.String(), `"success":true`)

	var names []string
	require.NoError(t, model.DB.Model(&model.Channel{}).Order("id").Pluck("name", &names).Error)
	require.Equal(t, []string{"batch #1", "batch #2", "batch sk-12345"}, names)
}
