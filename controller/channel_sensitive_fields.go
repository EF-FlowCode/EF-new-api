package controller

import (
	"net/http"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
)

// eflow: 带范围的访问令牌只有 channel:write 时不能改渠道的敏感字段（密钥、地址、类型、代理、
// 请求头覆盖）。单渠道更新和按标签批量更新共用这里的判断和错误响应。

const channelSensitiveWriteScope = "channel:sensitive_write"

func denyChannelSensitiveWrite(c *gin.Context) {
	c.Set("security_error_code", "ACCESS_TOKEN_SCOPE_DENIED")
	common.ApiErrorStatus(c, http.StatusForbidden,
		common.NewMessage("The access token lacks the required permission: {{scope}}", map[string]any{"scope": channelSensitiveWriteScope}),
		gin.H{"code": "ACCESS_TOKEN_SCOPE_DENIED"})
}

// channelHeaderOverrideChanged 判断请求是否要把请求头覆盖改成与现值不同的内容。
// 请求里没带该字段（nil）表示不改。
func channelHeaderOverrideChanged(origin, requested *string) bool {
	if requested == nil {
		return false
	}
	current := ""
	if origin != nil {
		current = *origin
	}
	return strings.TrimSpace(*requested) != strings.TrimSpace(current)
}

// tagEditChangesSensitiveFields 判断按标签批量更新是否会改动标签下任一渠道的地址或请求头覆盖。
// baseURL、headerOverride 为 nil 表示本次请求不改该字段。
func tagEditChangesSensitiveFields(tag string, baseURL, headerOverride *string) (bool, error) {
	if baseURL == nil && headerOverride == nil {
		return false, nil
	}
	channels, err := model.GetChannelsByTag(tag, false, false)
	if err != nil {
		return false, err
	}
	for _, channel := range channels {
		if baseURL != nil && (channel.BaseURL == nil || strings.TrimSpace(*channel.BaseURL) != *baseURL) {
			return true, nil
		}
		if channelHeaderOverrideChanged(channel.HeaderOverride, headerOverride) {
			return true, nil
		}
	}
	return false, nil
}
