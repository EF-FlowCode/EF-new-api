package claude

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 移植上游 080997bf2 计费部分（站长决定）：Claude 上游流已向客户端送出内容后中途报错，
// 已送达部分照收——有上游 usage 按 usage，没有就按已送达内容估算；error 事件在同一条流里
// 转给客户端。没有送出内容时维持原样：返回错误，由 relay 发 error 并退款。
func TestClaudeStreamErrorAfterOutputSettlesDeliveredPart(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })

	start := `{"type":"message_start","message":{"id":"msg_1","model":"claude-opus-5-5","usage":{"input_tokens":1000,"cache_read_input_tokens":300,"output_tokens":1}}}`
	emptyBlock := `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`
	text := `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello there, this is delivered text"}}`
	toolStart := `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"get_weather","input":{}}}`
	overloaded := `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`

	for _, tc := range []struct {
		name     string
		format   types.RelayFormat
		events   []string
		wantErr  bool
		wantBody []string
	}{
		{name: "error before any event returns the error", format: types.RelayFormatClaude, events: []string{overloaded}, wantErr: true},
		{name: "error after message_start and an empty block returns the error", format: types.RelayFormatClaude, events: []string{start, emptyBlock, overloaded}, wantErr: true},
		{name: "error after text reaches the client and bills it", format: types.RelayFormatClaude, events: []string{start, emptyBlock, text, overloaded}, wantBody: []string{"event: error\n", `"type":"overloaded_error"`, "request id: req-claude-err"}},
		{name: "error after a tool_use block bills it too", format: types.RelayFormatClaude, events: []string{start, toolStart, overloaded}, wantBody: []string{"event: error\n", `"overloaded_error"`}},
		{name: "converted chat stream gets the error frame and [DONE]", format: types.RelayFormatOpenAI, events: []string{start, emptyBlock, text, overloaded}, wantBody: []string{`"error":`, `"overloaded_error"`, "data: [DONE]"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			c.Set(common.RequestIdKey, "req-claude-err")
			info := &relaycommon.RelayInfo{RelayFormat: tc.format, IsStream: true, DisablePing: true, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "claude-opus-5-5"}}
			info.SetEstimatePromptTokens(1200)
			var body strings.Builder
			for _, event := range tc.events {
				body.WriteString("data: " + event + "\n\n")
			}
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body.String()))}

			usage, apiErr := ClaudeStreamHandler(c, resp, info)

			if tc.wantErr {
				require.NotNil(t, apiErr)
				assert.Nil(t, usage, "a failure without delivered content is refunded")
				assert.Equal(t, "overloaded_error", string(apiErr.GetErrorCode()))
				assert.NotContains(t, recorder.Body.String(), "Overloaded", "the relay sends the error once")
				return
			}
			require.Nil(t, apiErr)
			require.NotNil(t, usage)
			assert.Equal(t, 1000, usage.PromptTokens, "上游报告的输入照收")
			assert.Equal(t, 300, usage.PromptTokensDetails.CachedTokens)
			assert.GreaterOrEqual(t, usage.CompletionTokens, 1)
			assert.Equal(t, "anthropic", usage.UsageSemantic)
			for _, want := range tc.wantBody {
				assert.Contains(t, recorder.Body.String(), want)
			}
			require.NotNil(t, info.StreamStatus)
			assert.True(t, info.StreamStatus.HasErrors(), "日志 stream_status 记为失败")
			assert.True(t, info.StreamStatus.ResponseFailed())
			log := claudeStreamLog(c, info)
			if tc.format == types.RelayFormatClaude {
				assert.Equal(t, "error", log["last_event"])
				assert.Equal(t, false, log["suspected_truncation"])
			} else {
				assert.NotContains(t, log, "message_stop_received")
				assert.NotContains(t, log, "suspected_truncation")
			}
			anomaly, ok := common.GetContextKey(c, constant.ContextKeyBillingAnomaly)
			require.True(t, ok)
			assert.Equal(t, constant.BillingAnomalyOutputEstimated, anomaly)
		})
	}
}

// 客户端已断开（且不在用量宽限期内）时不往流里写 error。
func TestStreamErrorAfterOutputSkipsWriteWhenClientGone(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	ctx, cancel := context.WithCancel(req.Context())
	cancel()
	c.Request = req.WithContext(ctx)
	_, _ = c.Writer.WriteString("data: {}\n\n")
	info := &relaycommon.RelayInfo{RelayFormat: types.RelayFormatClaude, IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "claude-opus-5-5"}}
	claudeInfo := &ClaudeResponseInfo{Usage: &dto.Usage{}}
	claudeInfo.GotUpstreamEvent = true
	claudeInfo.ResponseText.WriteString("hello")
	claudeInfo.Usage.PromptTokens = 10

	usage, apiErr := SettleStreamErrorAfterOutput(c, info, claudeInfo, true, types.WithClaudeError(types.ClaudeError{Type: "overloaded_error", Message: "Overloaded"}, http.StatusInternalServerError))
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.NotContains(t, recorder.Body.String(), "Overloaded")
}
