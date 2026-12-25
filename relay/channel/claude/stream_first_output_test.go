package claude

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// eflow 自加（参照上游 b69778632）：Claude 流首字时间只在第一个带输出的事件记录。
func TestHasClaudeStreamOutput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		data string
		want bool
	}{
		{name: "message_start", data: `{"type":"message_start","message":{"id":"msg_1","usage":{"input_tokens":10,"output_tokens":1}}}`, want: false},
		{name: "ping", data: `{"type":"ping"}`, want: false},
		{name: "empty text block start", data: `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`, want: false},
		{name: "empty thinking block start", data: `{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}`, want: false},
		{name: "signature only delta", data: `{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"abc"}}`, want: false},
		{name: "empty partial json", data: `{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":""}}`, want: false},
		{name: "message_delta usage", data: `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":5}}`, want: false},
		{name: "content_block_stop", data: `{"type":"content_block_stop","index":0}`, want: false},
		{name: "error event", data: `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`, want: false},
		{name: "non-json", data: `oops`, want: false},
		{name: "text delta", data: `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hi"}}`, want: true},
		{name: "thinking delta", data: `{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Let me"}}`, want: true},
		{name: "tool input delta", data: `{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"city\""}}`, want: true},
		{name: "citations delta", data: `{"type":"content_block_delta","index":0,"delta":{"type":"citations_delta","citation":{"type":"web_search_result_location","url":"https://x"}}}`, want: true},
		{name: "tool_use block start", data: `{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"get_weather","input":{}}}`, want: true},
		{name: "server tool result block", data: `{"type":"content_block_start","index":2,"content_block":{"type":"web_search_tool_result","tool_use_id":"srvtoolu_1","content":[]}}`, want: true},
		{name: "redacted thinking block", data: `{"type":"content_block_start","index":0,"content_block":{"type":"redacted_thinking","data":"xyz"}}`, want: true},
		{name: "text block start with text", data: `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Hello"}}`, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, HasClaudeStreamOutput(tc.data))
			// 末次输出与首字共用同一组样本。无输出的事件必须保留之前的时间。
			var event dto.ClaudeResponse
			if err := common.UnmarshalJsonStr(tc.data, &event); err == nil {
				previous := time.Unix(1, 0)
				terminal := relaycommon.StreamTerminal{LastOutput: previous}
				observeClaudeEvent(&terminal, &event, tc.data)
				assert.Equal(t, tc.want, !terminal.LastOutput.Equal(previous))
			}
		})
	}
}

func TestClaudeStreamHandler_FirstResponseTimeWaitsForOutput(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	gin.SetMode(gin.TestMode)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	stream := true
	info := relaycommon.GenRelayInfoClaude(c, &dto.ClaudeRequest{Model: "claude-opus-5-5", Stream: &stream})
	info.IsStream = true
	info.DisablePing = true
	info.ChannelMeta = &relaycommon.ChannelMeta{UpstreamModelName: "claude-opus-5-5"}

	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		_, _ = fmt.Fprint(pw, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"model\":\"claude-opus-5-5\",\"usage\":{\"input_tokens\":12,\"output_tokens\":1}}}\n\n")
		_, _ = fmt.Fprint(pw, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
		_, _ = fmt.Fprint(pw, "event: ping\ndata: {\"type\":\"ping\"}\n\n")
		time.Sleep(80 * time.Millisecond)
		_, _ = fmt.Fprint(pw, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"hello\"}}\n\n")
		_, _ = fmt.Fprint(pw, "event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n")
		_, _ = fmt.Fprint(pw, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":3}}\n\n")
		_, _ = fmt.Fprint(pw, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}()

	usage, apiErr := ClaudeStreamHandler(c, &http.Response{Body: pr}, info)
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.Equal(t, 12, usage.PromptTokens)
	assert.Equal(t, 3, usage.CompletionTokens)
	assert.True(t, info.HasSendResponse())
	assert.GreaterOrEqual(t, info.FirstResponseTime.Sub(info.StartTime), 70*time.Millisecond, "message_start / 空 block / ping 不算首字")
	assert.Equal(t, 7, info.ReceivedResponseCount, "每个 data 事件仍计入接收数")
}
