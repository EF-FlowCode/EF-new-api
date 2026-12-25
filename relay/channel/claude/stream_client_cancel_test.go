package claude

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eflow.local/new-api/constant"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// A client that leaves mid-stream ends the handler without an error; usage is
// what the upstream reported so far plus the streamed text, not max_tokens.
func TestClaudeStreamHandlerClientCancelMidStream(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	gin.SetMode(gin.TestMode)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
	info := &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatClaude,
		IsStream:    true,
		DisablePing: true,
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "claude-opus-5-5"},
	}
	info.SetEstimatePromptTokens(50)

	pr, pw := io.Pipe()
	defer pw.Close()
	type result struct {
		promptTokens, completionTokens int
		err                            *types.NewAPIError
	}
	done := make(chan result, 1)
	go func() {
		usage, apiErr := ClaudeStreamHandler(c, &http.Response{Body: pr}, info)
		r := result{err: apiErr}
		if usage != nil {
			r.promptTokens, r.completionTokens = usage.PromptTokens, usage.CompletionTokens
		}
		done <- r
	}()

	_, err := io.WriteString(pw, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"model\":\"claude-opus-5-5\",\"usage\":{\"input_tokens\":12,\"output_tokens\":1}}}\n\n"+
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"hello streaming world\"}}\n\n")
	require.NoError(t, err)
	time.Sleep(200 * time.Millisecond)
	cancel()

	select {
	case r := <-done:
		require.Nil(t, r.err)
		require.Equal(t, 12, r.promptTokens, "input from upstream message_start")
		require.Positive(t, r.completionTokens, "output estimated from streamed text")
		require.Less(t, r.completionTokens, 100)
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not return after client cancel")
	}
	require.Equal(t, relaycommon.StreamEndReasonClientGone, info.StreamStatus.EndReason)
	require.Equal(t, false, claudeStreamLog(c, info)["suspected_truncation"])
	_, err = io.WriteString(pw, "data: {}\n")
	require.ErrorIs(t, err, io.ErrClosedPipe, "upstream body closed")
}
