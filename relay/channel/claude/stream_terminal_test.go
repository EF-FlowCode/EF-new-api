package claude

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/constant"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/service"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type cutClaudeStream struct{}

func (cutClaudeStream) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func claudeStreamLog(c *gin.Context, info *relaycommon.RelayInfo) map[string]any {
	other := service.GenerateTextOtherInfo(c, info, 1, 1, 1, 0, 0, 0, 1)
	return other["stream_status"].(map[string]any)
}

func TestClaudeStreamTerminalLog(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	const start = `{"type":"message_start","message":{"model":"deepseek-flash","usage":{"input_tokens":12}}}`
	const text = `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello"}}`
	const tool = `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"lookup","input":{}}}`
	const end = `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":3}}`
	const toolEnd = `{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":3}}`
	const stop = `{"type":"message_stop"}`
	for _, tc := range []struct {
		name                   string
		events                 []string
		last, reason           string
		complete, suspect, cut bool
	}{
		{name: "normal", events: []string{text, end, stop}, last: "message_stop", reason: "end_turn", complete: true},
		{name: "tool", events: []string{tool, toolEnd, stop}, last: "message_stop", reason: "tool_use", complete: true},
		{name: "missing stop after usage", events: []string{text, end}, last: "message_delta", reason: "end_turn", suspect: true},
		{name: "silent EOF", events: []string{text}, last: "content_block_delta", suspect: true},
		{name: "read failure", events: []string{text}, last: "content_block_delta", cut: true},
		{name: "compatible done", events: []string{text, "[DONE]"}, last: "content_block_delta"},
		{name: "bounded metadata", events: []string{text, `{"type":"private event","stop_reason":"private reason"}`}, last: "other", reason: "other", suspect: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			info := &relaycommon.RelayInfo{
				RelayFormat: types.RelayFormatClaude, IsStream: true, DisablePing: true, StartTime: time.Now(),
				ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "deepseek-flash"},
			}
			var body io.Reader = strings.NewReader("data: " + start + "\n\ndata: " + strings.Join(tc.events, "\n\ndata: ") + "\n\n")
			if tc.cut {
				body = io.MultiReader(body, cutClaudeStream{})
			}
			usage, apiErr := ClaudeStreamHandler(c, &http.Response{Body: io.NopCloser(body)}, info)
			require.Nil(t, apiErr)
			require.Nil(t, service.StreamAbortRetryError(c, info))
			require.Equal(t, 12, usage.PromptTokens)
			require.Equal(t, tc.cut, info.StreamStatus.ResponseFailed())
			require.Equal(t, tc.cut, info.StreamInterruptedAfterOutput(c))
			log := claudeStreamLog(c, info)
			require.Equal(t, tc.complete, log["message_stop_received"])
			require.Equal(t, tc.suspect, log["suspected_truncation"])
			require.Equal(t, tc.last, log["last_event"])
			require.GreaterOrEqual(t, log["last_output_at_ms"], info.StartTime.UnixMilli())
			if tc.complete {
				require.Equal(t, "completed", log["response_status"])
			} else {
				require.NotContains(t, log, "response_status")
			}
			if tc.reason != "" {
				require.Equal(t, tc.reason, log["stop_reason"])
			} else {
				require.NotContains(t, log, "stop_reason")
			}
			if tc.reason == "end_turn" || tc.reason == "tool_use" {
				require.Equal(t, 3, usage.CompletionTokens)
			}
			if tc.suspect {
				require.Equal(t, "ok", log["status"])
				require.Equal(t, "eof", log["end_reason"])
				require.NotContains(t, rec.Body.String(), "message_stop")
			}
			if tc.cut {
				require.Equal(t, "scanner_error", log["end_reason"])
				require.Equal(t, "error", log["status"])
			}
		})
	}
}
