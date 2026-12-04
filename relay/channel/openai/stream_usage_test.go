package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOverlayStreamUsageKeepsLatestAndFillsZeros(t *testing.T) {
	prev := &dto.Usage{PromptTokens: 100, TotalTokens: 100}
	prev.PromptTokensDetails.CachedTokens = 80
	prev.PromptTokensDetails.CacheCreationInputTokens = 15
	prev.InputTokensDetails = &dto.InputTokenDetails{CachedTokens: 80}

	next := &dto.Usage{PromptTokens: 0, CompletionTokens: 20, TotalTokens: 20}
	next.CompletionTokenDetails.ReasoningTokens = 5

	merged := overlayStreamUsage(prev, next)
	require.Equal(t, 100, merged.PromptTokens)
	require.Equal(t, 20, merged.CompletionTokens)
	require.Equal(t, 120, merged.TotalTokens)
	require.Equal(t, 80, merged.PromptTokensDetails.CachedTokens)
	require.Equal(t, 15, merged.PromptTokensDetails.CacheCreationInputTokens)
	require.Equal(t, 5, merged.CompletionTokenDetails.ReasoningTokens)
	require.NotNil(t, merged.InputTokensDetails)
	require.Equal(t, 80, merged.InputTokensDetails.CachedTokens)

	// 不改写输入，合并结果不与 prev 共享指针。
	merged.InputTokensDetails.CachedTokens = 1
	require.Equal(t, 80, prev.InputTokensDetails.CachedTokens)
	require.Equal(t, 0, next.PromptTokens)
}

func TestOverlayStreamUsageLatestNonZeroWins(t *testing.T) {
	prev := &dto.Usage{PromptTokens: 90, CompletionTokens: 3}
	prev.PromptTokensDetails.CachedTokens = 10
	next := &dto.Usage{PromptTokens: 100, CompletionTokens: 40}
	next.PromptTokensDetails.CachedTokens = 60

	merged := overlayStreamUsage(prev, next)
	require.Equal(t, 100, merged.PromptTokens)
	require.Equal(t, 40, merged.CompletionTokens)
	require.Equal(t, 60, merged.PromptTokensDetails.CachedTokens)
}

func runOaiStreamForUsage(t *testing.T, frames ...string) *dto.Usage {
	t.Helper()
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	lines := make([]string, 0, len(frames)+2)
	for _, frame := range frames {
		lines = append(lines, "data: "+frame)
	}
	lines = append(lines, "data: [DONE]", "")
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	c.Set(common.RequestIdKey, "stream-usage-test")
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(strings.Join(lines, "\n"))),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta:        &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"},
		RelayMode:          relayconstant.RelayModeChatCompletions,
		IsStream:           true,
		RelayFormat:        types.RelayFormatOpenAI,
		ShouldIncludeUsage: true,
		DisablePing:        true,
	}
	usage, apiErr := OaiStreamHandler(c, info, resp)
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	return usage
}

const (
	chunkHello  = `{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{"content":"hello"}}]}`
	chunkFinish = `{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`
)

func TestOaiStreamUsageStandardLastFrame(t *testing.T) {
	usage := runOaiStreamForUsage(t, chunkHello, chunkFinish,
		`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":20,"total_tokens":1020,"prompt_tokens_details":{"cached_tokens":800}}}`)
	require.Equal(t, 1000, usage.PromptTokens)
	require.Equal(t, 20, usage.CompletionTokens)
	require.Equal(t, 800, usage.PromptTokensDetails.CachedTokens)
}

// usage 附在倒数第二帧、最后一帧不带 usage：原先退回文本估算，缓存明细全丢。
func TestOaiStreamUsageFromSecondLastFrame(t *testing.T) {
	usage := runOaiStreamForUsage(t, chunkHello,
		`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":20,"total_tokens":1020,"prompt_tokens_details":{"cached_tokens":800,"cache_creation_input_tokens":150}}}`,
		chunkFinish)
	require.Equal(t, 1000, usage.PromptTokens)
	require.Equal(t, 20, usage.CompletionTokens)
	require.Equal(t, 800, usage.PromptTokensDetails.CachedTokens)
	require.Equal(t, 150, usage.PromptTokensDetails.CacheCreationTokensTotal())
}

// usage 拆帧：前面的帧给输入与缓存，最后一帧只给输出。原先缓存命中按全价输入计。
func TestOaiStreamUsageSplitAcrossFrames(t *testing.T) {
	usage := runOaiStreamForUsage(t,
		`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{"content":"hello"}}],"usage":{"prompt_tokens":1000,"completion_tokens":0,"total_tokens":1000,"prompt_tokens_details":{"cached_tokens":800}}}`,
		`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":0,"completion_tokens":20,"total_tokens":20}}`)
	require.Equal(t, 1000, usage.PromptTokens)
	require.Equal(t, 20, usage.CompletionTokens)
	require.Equal(t, 1020, usage.TotalTokens)
	require.Equal(t, 800, usage.PromptTokensDetails.CachedTokens)
}

// 只拿到输入侧 usage：输出仍按文本估算（不按 0 少收），输入与缓存用上游实际值。
func TestOaiStreamUsagePromptOnlyKeepsEstimatedCompletion(t *testing.T) {
	usage := runOaiStreamForUsage(t,
		`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{"content":"hello world, this is a longer answer"}}],"usage":{"prompt_tokens":1000,"completion_tokens":0,"total_tokens":1000,"prompt_tokens_details":{"cached_tokens":800}}}`,
		chunkFinish)
	require.Equal(t, 1000, usage.PromptTokens)
	require.Equal(t, 800, usage.PromptTokensDetails.CachedTokens)
	require.Greater(t, usage.CompletionTokens, 0)
	require.Equal(t, usage.PromptTokens+usage.CompletionTokens, usage.TotalTokens)
}

func TestOaiStreamUsageNoUsageFallsBackToEstimate(t *testing.T) {
	usage := runOaiStreamForUsage(t, chunkHello, chunkFinish)
	require.Greater(t, usage.CompletionTokens, 0)
	require.Zero(t, usage.PromptTokensDetails.CachedTokens)
}
