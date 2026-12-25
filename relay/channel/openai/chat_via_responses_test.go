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
	"eflow.local/new-api/service"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestResponsesToChatStreamDoesNotResendCompletedToolCall(t *testing.T) {
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })

	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	body := strings.Join([]string{
		`data: {"type":"response.created","response":{"id":"resp_1","model":"gpt-test"}}`,
		`data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup"}}`,
		`data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","output_index":0,"delta":"{\"q\":\"x\"}"}`,
		`data: {"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":"{\"q\":\"x\"}"}}`,
		`data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5}}}`,
		`data: [DONE]`,
		``,
	}, "\n")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	c.Set(common.RequestIdKey, "responses-test")
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta:        &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"},
		IsStream:           true,
		RelayFormat:        types.RelayFormatOpenAI,
		ShouldIncludeUsage: true,
		DisablePing:        true,
	}

	usage, apiErr := OaiResponsesToChatStreamHandler(c, info, resp)
	require.Nil(t, apiErr)
	require.Equal(t, 5, usage.TotalTokens)

	got := recorder.Body.String()
	require.Equal(t, 2, strings.Count(got, `"tool_calls":[`), got)
	require.Equal(t, 1, strings.Count(got, `"arguments":"{\"q\":\"x\"}"`), got)
	require.Contains(t, got, `"finish_reason":"tool_calls"`)
}

func TestResponsesToChatStreamUsesIncompleteUsageAndLengthFinish(t *testing.T) {
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })

	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	body := strings.Join([]string{
		`data: {"type":"response.created","response":{"id":"resp_2","model":"gpt-test"}}`,
		`data: {"type":"response.output_text.delta","delta":"partial"}`,
		`data: {"type":"response.incomplete","response":{"status":"incomplete","usage":{"input_tokens":10,"output_tokens":400,"total_tokens":410,"output_tokens_details":{"reasoning_tokens":380}}}}`,
		`data: [DONE]`,
		``,
	}, "\n")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	c.Set(common.RequestIdKey, "responses-incomplete-test")
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta:        &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"},
		IsStream:           true,
		RelayFormat:        types.RelayFormatOpenAI,
		ShouldIncludeUsage: true,
		DisablePing:        true,
	}

	usage, apiErr := OaiResponsesToChatStreamHandler(c, info, resp)
	require.Nil(t, apiErr)
	// The authoritative usage (including reasoning) must win over a text estimate.
	require.Equal(t, 410, usage.TotalTokens)
	require.Equal(t, 400, usage.CompletionTokens)
	require.Contains(t, recorder.Body.String(), `"finish_reason":"length"`)
}

func runResponsesToChatStream(t *testing.T, format types.RelayFormat, wrap func(gin.ResponseWriter) gin.ResponseWriter, events ...string) (string, *dto.Usage, *types.NewAPIError, *relaycommon.RelayInfo, *gin.Context) {
	t.Helper()
	service.InitTokenEncoders()
	c, recorder, info := newPendingStreamInfo(t, "/v1/chat/completions", format)
	info.SetEstimatePromptTokens(900)
	if wrap != nil {
		c.Writer = wrap(c.Writer)
	}
	var body strings.Builder
	for _, event := range events {
		body.WriteString("data: " + event + "\n\n")
	}
	usage, apiErr := OaiResponsesToChatStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body.String()))})
	return recorder.Body.String(), usage, apiErr, info, c
}

const (
	responsesTextDelta      = `{"type":"response.output_text.delta","output_index":0,"delta":"Let me check."}`
	responsesToolAdded      = `{"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup"}}`
	responsesToolArgsDelta  = `{"type":"response.function_call_arguments.delta","output_index":1,"delta":"{\"q\":1}"}`
	responsesToolDone       = `{"type":"response.output_item.done","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":"{\"q\":1}"}}`
	responsesCompletedUsage = `{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5}}}`
)

// 正文之后的工具调用不能丢，结束原因要让客户端去执行工具（参考上游 3a506f50f）。
func TestResponsesToChatStreamKeepsToolCallsAfterText(t *testing.T) {
	events := []string{responsesTextDelta, responsesToolAdded, responsesToolArgsDelta, responsesToolDone}
	got, usage, apiErr, _, _ := runResponsesToChatStream(t, types.RelayFormatOpenAI, nil, append(events, responsesCompletedUsage)...)
	require.Nil(t, apiErr)
	require.Equal(t, 5, usage.TotalTokens)
	require.Contains(t, got, `"content":"Let me check."`)
	require.Contains(t, got, `"name":"lookup"`)
	require.Equal(t, 1, strings.Count(got, `"arguments":"{\"q\":1}"`), got)
	require.Contains(t, got, `"finish_reason":"tool_calls"`)
	require.NotContains(t, got, `"finish_reason":"stop"`)

	got, _, apiErr, _, _ = runResponsesToChatStream(t, types.RelayFormatOpenAI, nil, append(events, `{"type":"response.incomplete","response":{"status":"incomplete"}}`)...)
	require.Nil(t, apiErr)
	require.Contains(t, got, `"name":"lookup"`)
	require.Contains(t, got, `"finish_reason":"length"`)

	got, _, apiErr, _, _ = runResponsesToChatStream(t, types.RelayFormatClaude, nil, append(events, responsesCompletedUsage)...)
	require.Nil(t, apiErr)
	require.Contains(t, got, `"text":"Let me check."`)
	require.Contains(t, got, `"type":"tool_use"`)
	require.Contains(t, got, `"stop_reason":"tool_use"`)
	require.Equal(t, 1, strings.Count(got, "event: message_stop"), got)
}

func TestResponsesToChatStreamForwardsCustomTool(t *testing.T) {
	got, _, apiErr, _, _ := runResponsesToChatStream(t, types.RelayFormatOpenAI, nil,
		responsesTextDelta,
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"custom_tool_call","id":"ctc_1","call_id":"call_c","name":"apply_patch","input":""}}`,
		`{"type":"response.custom_tool_call_input.delta","item_id":"ctc_1","output_index":1,"delta":"patch body"}`,
		`{"type":"response.custom_tool_call_input.done","item_id":"ctc_1","output_index":1,"input":"patch body"}`,
		`{"type":"response.output_item.done","output_index":1,"item":{"type":"custom_tool_call","id":"ctc_1","call_id":"call_c","name":"apply_patch","input":"patch body"}}`,
		responsesCompletedUsage)
	require.Nil(t, apiErr)
	require.Contains(t, got, `"tool_calls":[{"index":0,"id":"call_c","type":"custom","custom":{"name":"apply_patch","input":""}}]`)
	require.Contains(t, got, `"tool_calls":[{"index":0,"id":"call_c","type":"custom","custom":{"input":"patch body"}}]`)
	require.Equal(t, 1, strings.Count(got, "patch body"), got)
	require.NotContains(t, got, `"function"`)
	require.Contains(t, got, `"finish_reason":"tool_calls"`)
}

// 已交付内容后中断：按已交付结算并明确报错；没有输出时返回错误，由外层重试。
func TestResponsesToChatStreamInterrupted(t *testing.T) {
	const created = `{"type":"response.created","response":{"id":"resp_1","model":"gpt-test"}}`
	failures := []struct {
		name          string
		events        []string
		input, output int
	}{
		{"failed with usage", []string{`{"type":"response.failed","response":{"error":{"type":"server_error","message":"boom"},"usage":{"input_tokens":91,"output_tokens":3}}}`}, 91, 3},
		{"failed with input only", []string{`{"type":"response.failed","response":{"error":{"type":"server_error","message":"boom"},"usage":{"input_tokens":91,"output_tokens":0}}}`}, 91, 0},
		{"failed without usage", []string{`{"type":"response.failed","response":{"error":{"type":"server_error","message":"boom"}}}`}, 900, 0},
		{"top level error", []string{`{"type":"error","code":"server_error","message":"boom"}`}, 900, 0},
		{"no terminal event", nil, 900, 0},
	}
	for _, format := range []types.RelayFormat{types.RelayFormatOpenAI, types.RelayFormatClaude, types.RelayFormatGemini} {
		for _, tc := range failures {
			t.Run(string(format)+"/"+tc.name, func(t *testing.T) {
				got, usage, apiErr, info, c := runResponsesToChatStream(t, format, nil, append([]string{created, responsesTextDelta}, tc.events...)...)
				require.Nil(t, apiErr)
				require.NotNil(t, usage)
				require.Equal(t, tc.input, usage.PromptTokens)
				if tc.output > 0 {
					require.Equal(t, tc.output, usage.CompletionTokens)
				} else {
					require.Positive(t, usage.CompletionTokens)
					require.Less(t, usage.CompletionTokens, 20)
					require.NotZero(t, common.GetContextKeyInt(c, constant.ContextKeyBillingAnomaly))
				}
				require.Equal(t, usage.PromptTokens+usage.CompletionTokens, usage.TotalTokens)
				require.Equal(t, 1, strings.Count(got, `"error":{`), got)
				require.NotContains(t, got, `"finish_reason":"stop"`)
				require.NotContains(t, got, "message_stop")
				require.NotContains(t, got, `"finishReason":"STOP"`)
				require.True(t, info.StreamInterruptedAfterOutput(c))

				got, usage, apiErr, _, c = runResponsesToChatStream(t, format, nil, append([]string{created}, tc.events...)...)
				require.NotNil(t, apiErr)
				require.Nil(t, usage)
				require.False(t, apiErr.IsSkipRetry())
				require.GreaterOrEqual(t, apiErr.StatusCode, 500)
				require.False(t, c.Writer.Written())
				require.Empty(t, got)
			})
		}
	}
}

// 客户端中途断开：已收到的部分照常结算，没送达的内容不计入估算。
func TestResponsesToChatStreamClientWriteFailureSettlesDelivered(t *testing.T) {
	fail := func(w gin.ResponseWriter) gin.ResponseWriter { return responsesFailedWrite{w} }
	lost := `{"type":"response.output_text.delta","delta":"NOT_DELIVERED ` + strings.Repeat("word ", 200) + `"}`
	got, usage, apiErr, info, c := runResponsesToChatStream(t, types.RelayFormatOpenAI, fail, responsesTextDelta, lost, responsesCompletedUsage)
	require.Nil(t, apiErr)
	require.Equal(t, 900, usage.PromptTokens)
	require.Positive(t, usage.CompletionTokens)
	require.Less(t, usage.CompletionTokens, 20)
	require.NotContains(t, got, `"error"`)
	require.False(t, info.StreamInterruptedAfterOutput(c))
}

// 只在结束事件里给出内容时也要送达；原始思维链不转发，正常结束只发一次结束帧。
func TestResponsesToChatStreamTerminalOutput(t *testing.T) {
	const terminal = `{"type":"response.completed","response":{"status":"completed","output":[` +
		`{"type":"reasoning","content":[{"type":"reasoning_text","text":"RAW_THOUGHT"}]},` +
		`{"type":"message","content":[{"type":"output_text","text":"only at the end"}]}],` +
		`"usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5}}}`
	for format, stop := range map[types.RelayFormat]string{
		types.RelayFormatOpenAI: `"finish_reason":"stop"`,
		types.RelayFormatClaude: "event: message_stop",
		types.RelayFormatGemini: `"finishReason":"STOP"`,
	} {
		t.Run(string(format), func(t *testing.T) {
			got, usage, apiErr, info, c := runResponsesToChatStream(t, format, nil,
				`{"type":"response.reasoning_text.delta","delta":"RAW_THOUGHT"}`, terminal)
			require.Nil(t, apiErr)
			require.Equal(t, 5, usage.TotalTokens)
			require.Contains(t, got, "only at the end")
			require.NotContains(t, got, "RAW_THOUGHT")
			require.Contains(t, got, stop)
			require.NotContains(t, got, `"error"`)
			require.False(t, info.StreamInterruptedAfterOutput(c))
			require.Zero(t, common.GetContextKeyInt(c, constant.ContextKeyBillingAnomaly))
		})
	}
}
