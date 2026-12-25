package relay

import (
	"eflow.local/new-api/constant"
	"eflow.local/new-api/relay/channel/claude"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type upstreamCut struct{}

func (upstreamCut) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestStreamChannelPolicy(t *testing.T) {
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = old })
	const start = "data: {\"type\":\"message_start\",\"message\":{\"model\":\"m\",\"usage\":{\"input_tokens\":21}}}\n\n"
	const content = "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"some delivered content\"}}\n\n"
	const terminal = "data: {\"type\":\"message_stop\"}\n\n"
	for _, tc := range []struct {
		name, body                              string
		strict, waive, cut, refund, interrupted bool
	}{
		{name: "default incomplete", body: start + content},
		{name: "strict complete", body: start + content + terminal, strict: true},
		{name: "strict after output", body: start + content, strict: true, interrupted: true},
		{name: "strict before output", body: start, strict: true, refund: true},
		{name: "empty opt in", waive: true, refund: true},
		{name: "start only", body: start, waive: true, refund: true},
		{name: "upstream cut", body: start + content, waive: true, cut: true, interrupted: true},
		{name: "start then cut", body: start, waive: true, cut: true, refund: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
			info := &relaycommon.RelayInfo{IsStream: true, DisablePing: true, RelayFormat: types.RelayFormatClaude, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "m"}}
			info.ChannelSetting.StrictStreamTerminal = tc.strict
			info.ChannelSetting.NoChargeEmptyFailure = tc.waive
			var r io.Reader = strings.NewReader(tc.body)
			if tc.cut {
				r = io.MultiReader(r, upstreamCut{})
			}
			usage, e := claude.ClaudeStreamHandler(c, &http.Response{Body: io.NopCloser(r)}, info)
			if e == nil {
				e = finishRelayStream(c, info)
			}
			require.Equal(t, tc.refund, e != nil)
			require.Equal(t, tc.interrupted, info.StreamInterruptedAfterOutput(c))
			if tc.interrupted {
				require.Equal(t, 1, strings.Count(w.Body.String(), "event: error"))
				require.Equal(t, 21, usage.PromptTokens)
				require.Positive(t, usage.CompletionTokens)
				require.True(t, info.StreamStatus.ResponseFailed())
			}
		})
	}
}
