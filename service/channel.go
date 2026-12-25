package service

import (
	"errors"
	"fmt"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/types"
)

func formatNotifyType(channelId int, status int) string {
	return fmt.Sprintf("%s_%d_%d", dto.NotifyTypeChannelUpdate, channelId, status)
}

// RootUserLanguage returns the saved language of the root user, who receives
// channel notices; it is empty when the root user saved none.
func RootUserLanguage() string {
	root := model.GetRootUser()
	if root == nil {
		return ""
	}
	return root.GetSetting().Language
}

// disable & notify
func DisableChannel(channelError types.ChannelError, reason string) {
	common.SysLog(common.LogText("channel %q (#%d) failed, disabling it, reason: %s", channelError.ChannelName, channelError.ChannelId, common.LocalLogPreview(reason)))

	// 检查是否启用自动禁用功能
	if !channelError.AutoBan {
		common.SysLog(common.LogText("channel %q (#%d) has automatic disabling turned off, skipping", channelError.ChannelName, channelError.ChannelId))
		return
	}

	success := model.UpdateChannelStatus(channelError.ChannelId, channelError.UsingKey, common.ChannelStatusAutoDisabled, reason)
	if success {
		lang := RootUserLanguage()
		params := map[string]any{"Name": channelError.ChannelName, "Id": channelError.ChannelId, "Reason": reason}
		subject := i18n.Translate(lang, i18n.MsgChannelNotifyDisabledSubject, params)
		content := i18n.Translate(lang, i18n.MsgChannelNotifyDisabledContent, params)
		NotifyRootUser(formatNotifyType(channelError.ChannelId, common.ChannelStatusAutoDisabled), subject, content)
	}
}

func EnableChannel(channelId int, usingKey string, channelName string) {
	success := model.UpdateChannelStatus(channelId, usingKey, common.ChannelStatusEnabled, "")
	if success {
		lang := RootUserLanguage()
		params := map[string]any{"Name": channelName, "Id": channelId}
		subject := i18n.Translate(lang, i18n.MsgChannelNotifyEnabledSubject, params)
		content := i18n.Translate(lang, i18n.MsgChannelNotifyEnabledContent, params)
		NotifyRootUser(formatNotifyType(channelId, common.ChannelStatusEnabled), subject, content)
	}
}

// RelayErrorSource 判断一次失败出在哪里："channel" 是渠道自身的 key 或配置（channel:* 错误码），
// "transport" 是连不上上游，"upstream" 是上游返回的错误，"local" 是 new-api 在没有上游应答
// 的情况下自己产生的错误。适配器也会用 new-api 错误值上报上游应答，所以响应类错误码算上游；
// 包裹了另一个 relay 错误的本地错误按内层来源判（移植上游 1c63cc8c9）。
func RelayErrorSource(err *types.NewAPIError) string {
	if err == nil {
		return ""
	}
	switch {
	case types.IsChannelError(err):
		return "channel"
	case err.GetErrorCode() == types.ErrorCodeDoRequestFailed:
		return "transport"
	case err.GetErrorType() != types.ErrorTypeNewAPIError:
		return "upstream"
	}
	switch err.GetErrorCode() {
	case types.ErrorCodeReadResponseBodyFailed, types.ErrorCodeBadResponseStatusCode, types.ErrorCodeBadResponse,
		types.ErrorCodeBadResponseBody, types.ErrorCodeEmptyResponse, types.ErrorCodeAwsInvokeError:
		return "upstream"
	}
	var inner *types.NewAPIError
	if errors.As(err.Unwrap(), &inner) && inner != err {
		return RelayErrorSource(inner)
	}
	return "local"
}

func ShouldDisableChannelWithPolicy(err *types.NewAPIError, policy operation_setting.ChannelFailurePolicy) bool {
	if !policy.AutomaticDisableChannelEnabled {
		return false
	}
	if err == nil {
		return false
	}
	// 渠道 key / 配置错误对所有请求都会失败，禁用；new-api 自己产生的本地错误一律不禁用：
	// 请求可能根本没到上游，错误文本还可能带着客户端输入，误中禁用关键词（移植上游 1c63cc8c9）。
	switch RelayErrorSource(err) {
	case "channel":
		return true
	case "local":
		return false
	}
	if types.IsSkipRetryError(err) {
		return false
	}
	if policy.ShouldDisableByStatusCode(err.StatusCode) {
		return true
	}

	lowerMessage := strings.ToLower(err.Error())
	search, _ := AcSearch(lowerMessage, policy.AutomaticDisableKeywords, true)
	return search
}

func ShouldEnableChannelWithPolicy(newAPIError *types.NewAPIError, status int, policy operation_setting.ChannelFailurePolicy) bool {
	if !policy.AutomaticEnableChannelEnabled {
		return false
	}
	if newAPIError != nil {
		return false
	}
	if status != common.ChannelStatusAutoDisabled {
		return false
	}
	return true
}
