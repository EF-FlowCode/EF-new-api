package advancedcustom

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func claudeResponsesRouteConfig() *dto.AdvancedCustomConfig {
	return &dto.AdvancedCustomConfig{Routes: []dto.AdvancedCustomRoute{{
		IncomingPath: "/v1/responses",
		UpstreamPath: "/v1/messages",
		Converter:    dto.AdvancedCustomConverterOpenAIResponsesToAnthropicMessages,
		Auth: &dto.AdvancedCustomRouteAuth{
			Type:  dto.AdvancedCustomAuthTypeHeader,
			Name:  "x-api-key",
			Value: "{api_key}",
		},
	}}}
}

func claudeResponsesTestInfo(stream bool) *relaycommon.RelayInfo {
	info := advancedCustomTestInfo(claudeResponsesRouteConfig())
	info.RelayFormat = types.RelayFormatOpenAIResponses
	info.RelayMode = relayconstant.RelayModeResponses
	info.RequestURLPath = "/v1/responses"
	info.OriginModelName = "claude-test"
	info.UpstreamModelName = "claude-test"
	info.IsStream = stream
	info.DisablePing = true
	return info
}

func TestAdaptorResponsesToClaudeMessagesRequest(t *testing.T) {
	adaptor := &Adaptor{}
	info := claudeResponsesTestInfo(false)
	c := advancedCustomTestContext("/v1/responses")
	converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
		Model:        "claude-test",
		Instructions: json.RawMessage(`"be brief"`),
		Input:        json.RawMessage(`"hello"`),
	})
	require.NoError(t, err)
	claudeReq, ok := converted.(*dto.ClaudeRequest)
	require.True(t, ok)
	assert.Equal(t, "claude-test", claudeReq.Model)
	assert.NotNil(t, claudeReq.System)
	require.Len(t, claudeReq.Messages, 1)
	assert.Equal(t, "user", claudeReq.Messages[0].Role)
	assert.EqualValues(t, types.RelayFormatClaude, info.GetFinalRequestRelayFormat())

	requestURL, err := adaptor.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://gateway.example/v1/messages", requestURL)
	header := http.Header{}
	require.NoError(t, adaptor.SetupRequestHeader(c, &header, info))
	assert.Equal(t, "sk-test", header.Get("x-api-key"))
	assert.Equal(t, "2023-06-01", header.Get("anthropic-version"))
	assert.Empty(t, header.Get("Authorization"))

	// The route converts the body, so it cannot forward the client body as-is.
	passThrough := &Adaptor{}
	_, err = passThrough.DoRequest(c, claudeResponsesTestInfo(false), strings.NewReader(`{}`))
	require.Error(t, err)
}

func TestAdaptorClaudeMessagesResponseToResponses(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	info := claudeResponsesTestInfo(false)
	body := `{"id":"msg_1","type":"message","model":"claude-test","role":"assistant","content":[{"type":"text","text":"hi"}],"stop_reason":"end_turn","usage":{"input_tokens":2,"cache_read_input_tokens":10,"cache_creation_input_tokens":4,"output_tokens":3}}`

	got, apiErr := (&Adaptor{}).DoResponse(c, &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}, info)
	require.Nil(t, apiErr)
	usage, ok := got.(*dto.Usage)
	require.True(t, ok)
	// Billing reads Anthropic semantics, exactly as for a Claude channel.
	assert.Equal(t, "anthropic", usage.UsageSemantic)
	assert.Equal(t, 2, usage.PromptTokens)
	assert.Equal(t, 3, usage.CompletionTokens)
	assert.Equal(t, 10, usage.PromptTokensDetails.CachedTokens)
	assert.Equal(t, 4, usage.PromptTokensDetails.CachedCreationTokens)
	assert.EqualValues(t, types.RelayFormatClaude, info.GetFinalRequestRelayFormat())

	var response dto.OpenAIResponsesResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	assert.Equal(t, "response", response.Object)
	assert.Contains(t, recorder.Body.String(), `"type":"output_text"`)
	assert.Contains(t, recorder.Body.String(), `"text":"hi"`)
	assert.NotContains(t, recorder.Body.String(), `"stop_reason"`)
	require.NotNil(t, response.Usage)
	// The client sees OpenAI-style usage: input includes cache reads and writes.
	assert.Equal(t, 16, response.Usage.InputTokens)
	assert.Equal(t, 3, response.Usage.OutputTokens)
	assert.Equal(t, 19, response.Usage.TotalTokens)
}

func TestAdaptorClaudeMessagesStreamToResponses(t *testing.T) {
	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 60
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Request.Header.Set("Accept", "text/event-stream")
	info := claudeResponsesTestInfo(true)
	stream := "data: " + `{"type":"message_start","message":{"id":"msg_1","type":"message","model":"claude-test","role":"assistant","content":[],"usage":{"input_tokens":2,"cache_read_input_tokens":10,"cache_creation_input_tokens":4,"output_tokens":0}}}` + "\n\n" +
		"data: " + `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}` + "\n\n" +
		"data: " + `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}` + "\n\n" +
		"data: " + `{"type":"content_block_stop","index":0}` + "\n\n" +
		"data: " + `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":3}}` + "\n\n" +
		"data: " + `{"type":"message_stop"}` + "\n\n"

	got, apiErr := (&Adaptor{}).DoResponse(c, &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(stream)),
	}, info)
	require.Nil(t, apiErr)
	usage, ok := got.(*dto.Usage)
	require.True(t, ok)
	assert.Equal(t, "anthropic", usage.UsageSemantic)
	assert.Equal(t, 2, usage.PromptTokens)
	assert.Equal(t, 3, usage.CompletionTokens)
	assert.Equal(t, 10, usage.PromptTokensDetails.CachedTokens)
	assert.Equal(t, 4, usage.PromptTokensDetails.CachedCreationTokens)
	assert.Nil(t, c.Value(string(constant.ContextKeyBillingAnomaly)), "complete upstream usage is not estimated")

	events := recorder.Body.String()
	assert.Contains(t, events, `"type":"response.created"`)
	assert.Contains(t, events, `"type":"response.output_text.delta"`)
	assert.Contains(t, events, `"delta":"hi"`)
	assert.Contains(t, events, `"type":"response.completed"`)
	assert.NotContains(t, events, `"message_start"`)
	assert.Contains(t, events, "[DONE]")

	var completed *dto.ResponsesStreamResponse
	for _, line := range strings.Split(events, "\n") {
		data, found := strings.CutPrefix(line, "data: ")
		if !found || !strings.Contains(data, `"response.completed"`) {
			continue
		}
		var event dto.ResponsesStreamResponse
		require.NoError(t, json.Unmarshal([]byte(data), &event))
		completed = &event
	}
	require.NotNil(t, completed)
	require.NotNil(t, completed.Response)
	require.NotNil(t, completed.Response.Usage)
	assert.Equal(t, 16, completed.Response.Usage.InputTokens)
	assert.Equal(t, 3, completed.Response.Usage.OutputTokens)
}

func TestAdaptorClaudeMessagesStreamErrorEvent(t *testing.T) {
	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 60
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	stream := "data: " + `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}` + "\n\n"

	_, apiErr := (&Adaptor{}).DoResponse(c, &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(stream)),
	}, claudeResponsesTestInfo(true))
	require.NotNil(t, apiErr)
	assert.Contains(t, apiErr.Error(), "Overloaded")
}

// eflow：Claude→Responses 桥与原生 Claude 流同口径——首字等到第一个真正带输出的事件才记，
// 已向客户端送出内容后上游报错则已送达部分照收（错误事件转给客户端，分组监控记为已送达后中断）。
func claudeResponsesStreamInfo(c *gin.Context) *relaycommon.RelayInfo {
	info := relaycommon.GenRelayInfoResponses(c, &dto.OpenAIResponsesRequest{Model: "claude-test"})
	base := claudeResponsesTestInfo(true)
	info.ChannelMeta = base.ChannelMeta
	info.RelayFormat = base.RelayFormat
	info.RelayMode = base.RelayMode
	info.RequestURLPath = base.RequestURLPath
	info.OriginModelName = base.OriginModelName
	info.UpstreamModelName = base.UpstreamModelName
	info.IsStream = true
	info.DisablePing = true
	return info
}

func TestAdvancedCustomClaudeToResponsesStream_FirstResponseWaitsForOutput(t *testing.T) {
	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 60
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	info := claudeResponsesStreamInfo(c)
	require.True(t, info.IsFirstResponsePending())

	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		_, _ = io.WriteString(pw, "data: "+`{"type":"message_start","message":{"id":"msg_1","type":"message","model":"claude-test","role":"assistant","content":[],"usage":{"input_tokens":2,"output_tokens":0}}}`+"\n\n")
		_, _ = io.WriteString(pw, "data: "+`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`+"\n\n")
		time.Sleep(80 * time.Millisecond)
		_, _ = io.WriteString(pw, "data: "+`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}`+"\n\n")
		_, _ = io.WriteString(pw, "data: "+`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`+"\n\n")
		_, _ = io.WriteString(pw, "data: "+`{"type":"message_stop"}`+"\n\n")
	}()

	got, apiErr := advancedCustomClaudeToResponsesStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: pr})
	require.Nil(t, apiErr)
	require.NotNil(t, got)
	assert.GreaterOrEqual(t, info.FirstResponseTime.Sub(info.StartTime), 70*time.Millisecond, "message_start 和空内容块不算首字")
}

func TestAdvancedCustomClaudeToResponsesStream_ErrorAfterOutputSettlesDeliveredPart(t *testing.T) {
	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 60
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })
	gin.SetMode(gin.TestMode)
	start := `{"type":"message_start","message":{"id":"msg_1","type":"message","model":"claude-test","role":"assistant","content":[],"usage":{"input_tokens":1000,"cache_read_input_tokens":300,"output_tokens":1}}}`
	emptyBlock := `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`
	text := `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello there, this is delivered text"}}`
	overloaded := `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`

	for _, tc := range []struct {
		name    string
		events  []string
		wantErr bool
	}{
		{name: "error before content is returned for retry and refund", events: []string{start, emptyBlock, overloaded}, wantErr: true},
		{name: "error after content bills the delivered part", events: []string{start, emptyBlock, text, overloaded}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			info := claudeResponsesStreamInfo(c)
			info.SetEstimatePromptTokens(1200)
			var body strings.Builder
			for _, event := range tc.events {
				body.WriteString("data: " + event + "\n\n")
			}

			got, apiErr := advancedCustomClaudeToResponsesStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body.String()))})

			if tc.wantErr {
				require.NotNil(t, apiErr)
				assert.Nil(t, got, "no usage when nothing was delivered")
				assert.Equal(t, "overloaded_error", string(apiErr.GetErrorCode()))
				return
			}
			require.Nil(t, apiErr)
			usage, ok := got.(*dto.Usage)
			require.True(t, ok)
			require.NotNil(t, usage)
			assert.Equal(t, 1000, usage.PromptTokens, "上游报告的输入照收")
			assert.Equal(t, 300, usage.PromptTokensDetails.CachedTokens)
			assert.GreaterOrEqual(t, usage.CompletionTokens, 1)
			assert.Contains(t, recorder.Body.String(), `"overloaded_error"`, "错误事件转给客户端")
			assert.True(t, info.StreamInterruptedAfterOutput(c), "分组监控记为已送达后中断")
		})
	}
}
