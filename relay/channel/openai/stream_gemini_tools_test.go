package openai

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/relay/helper"
	"eflow.local/new-api/service"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const (
	geminiToolStart  = `{"id":"c1","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"lookup","arguments":""}}]}}]}`
	geminiToolArgs1  = `{"id":"c1","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"q\":"}}]}}]}`
	geminiToolArgs2  = `{"id":"c1","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1}"}}]}}]}`
	geminiToolFinish = `{"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`
	geminiToolUsage  = `{"id":"c1","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14}}`
	geminiToolCall   = `"functionCall":{"name":"lookup","args":{"q":1}}`
)

func runGeminiClientStream(t *testing.T, tail io.Reader, frames ...string) (string, *dto.Usage, *types.NewAPIError, *relaycommon.RelayInfo, *gin.Context) {
	t.Helper()
	service.InitTokenEncoders()
	c, recorder, info := newPendingStreamInfo(t, "/v1beta/models/gemini-test:streamGenerateContent", types.RelayFormatGemini)
	var body strings.Builder
	for _, frame := range frames {
		body.WriteString("data: " + frame + "\n\n")
	}
	usage, apiErr := OaiStreamHandler(c, info, &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(io.MultiReader(strings.NewReader(body.String()), tail)),
	})
	return recorder.Body.String(), usage, apiErr, info, c
}

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

// Gemini 客户端收到的必须是一个参数完整的调用，而不是逐个分片。
func TestOaiStreamGeminiClientGetsWholeToolCall(t *testing.T) {
	got, usage, apiErr, info, c := runGeminiClientStream(t, strings.NewReader("data: [DONE]\n\n"),
		chunkHello, geminiToolStart, geminiToolArgs1, geminiToolArgs2, geminiToolFinish, geminiToolUsage)
	require.Nil(t, apiErr)
	require.Equal(t, 14, usage.TotalTokens)
	require.Contains(t, got, `"text":"hello"`)
	require.Equal(t, 1, strings.Count(got, `"functionCall"`), got)
	require.Contains(t, got, geminiToolCall)
	require.Equal(t, 1, strings.Count(got, `"finishReason":"STOP"`), got)
	require.False(t, info.StreamInterruptedAfterOutput(c))
}

// 调用还没攒完上游就断了：没有送达内容时要能重试；已有正文时按中断结算。
func TestOaiStreamGeminiClientInterruptedToolCall(t *testing.T) {
	for name, newTail := range map[string]func() io.Reader{
		"connection error": func() io.Reader { return brokenBody{} },
		"eof":              func() io.Reader { return strings.NewReader("") },
		"done":             func() io.Reader { return strings.NewReader("data: [DONE]\n\n") },
	} {
		t.Run(name, func(t *testing.T) {
			got, _, apiErr, info, c := runGeminiClientStream(t, newTail(), geminiToolStart, geminiToolArgs1)
			if apiErr == nil {
				apiErr = service.StreamAbortRetryError(c, info)
			}
			require.NotNil(t, apiErr)
			require.GreaterOrEqual(t, apiErr.StatusCode, 500)
			require.False(t, types.IsSkipRetryError(apiErr))
			require.Empty(t, got)

			got, usage, apiErr, info, c := runGeminiClientStream(t, newTail(), chunkHello, geminiToolStart, geminiToolArgs1)
			require.Nil(t, apiErr)
			require.NotNil(t, usage)
			require.Nil(t, service.StreamAbortRetryError(c, info))
			require.True(t, info.StreamInterruptedAfterOutput(c))
			require.Contains(t, got, `"text":"hello"`)
			require.NotContains(t, got, "functionCall")
			require.NotContains(t, got, "finishReason\":\"STOP")
		})
	}
}

// 攒参数时补发的空帧只为保活：不算送达内容，断流后仍按没有输出处理。
func TestOaiStreamGeminiClientKeepAliveWhileHolding(t *testing.T) {
	old := helper.GeminiHeldKeepAliveInterval
	helper.GeminiHeldKeepAliveInterval = 0
	t.Cleanup(func() { helper.GeminiHeldKeepAliveInterval = old })

	got, _, apiErr, _, _ := runGeminiClientStream(t, strings.NewReader("data: [DONE]\n\n"),
		geminiToolStart, geminiToolArgs1, geminiToolArgs2, geminiToolFinish, geminiToolUsage)
	require.Nil(t, apiErr)
	require.Equal(t, 3, strings.Count(got, `{"candidates":[{"content":{"role":"model","parts":[]},"index":0}]}`), got)
	require.Equal(t, 1, strings.Count(got, geminiToolCall), got)

	_, _, apiErr, info, c := runGeminiClientStream(t, brokenBody{}, geminiToolStart, geminiToolArgs1)
	require.Nil(t, apiErr)
	require.False(t, info.ClientReceivedOutput(c))
	require.NotNil(t, service.StreamAbortRetryError(c, info))
}

// Responses 上游的估算只算送达的内容：没发出的调用不收费，正常发出的要算。
func TestResponsesToGeminiStreamToolCallSettlement(t *testing.T) {
	longArgs := `{"type":"response.function_call_arguments.delta","output_index":1,"delta":"{\"q\":\"` + strings.Repeat("word ", 200) + `\"}"}`
	events := []string{responsesTextDelta, responsesToolAdded, longArgs}

	got, usage, apiErr, info, c := runResponsesToChatStream(t, types.RelayFormatGemini, nil, events...)
	require.Nil(t, apiErr)
	require.NotContains(t, got, "functionCall")
	require.True(t, info.StreamInterruptedAfterOutput(c))
	require.Positive(t, usage.CompletionTokens)
	require.Less(t, usage.CompletionTokens, 20)

	got, usage, apiErr, _, c = runResponsesToChatStream(t, types.RelayFormatGemini, nil, append(events, `{"type":"response.completed","response":{"status":"completed"}}`)...)
	require.Nil(t, apiErr)
	require.Equal(t, 1, strings.Count(got, `"functionCall"`), got)
	require.Contains(t, got, `"name":"lookup"`)
	require.Greater(t, usage.CompletionTokens, 150)
	require.NotZero(t, common.GetContextKeyInt(c, constant.ContextKeyBillingAnomaly))

	got, usage, apiErr, _, _ = runResponsesToChatStream(t, types.RelayFormatGemini, nil, responsesToolAdded, longArgs)
	require.NotNil(t, apiErr)
	require.Nil(t, usage)
	require.False(t, apiErr.IsSkipRetry())
	require.Empty(t, got)
}
