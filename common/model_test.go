package common_test

import (
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"github.com/stretchr/testify/assert"
)

// /v1/models 与模型广场按 DeepSeek 实际支持的协议上报端点：Chat、Responses、Anthropic。
func TestDeepSeekChatModelsReportEveryServedProtocol(t *testing.T) {
	assert.Equal(t, []constant.EndpointType{
		constant.EndpointTypeOpenAI,
		constant.EndpointTypeOpenAIResponse,
		constant.EndpointTypeAnthropic,
	}, common.GetEndpointTypesByChannelType(constant.ChannelTypeDeepSeek, "deepseek-flash"))
}
