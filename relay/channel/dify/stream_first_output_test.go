package dify

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// eflow 自加（参照上游 b69778632）：Dify 流首字在第一个 answer 非空的 message / agent_message 记录。
func TestDifyStreamHasOutput(t *testing.T) {
	assert.False(t, difyStreamHasOutput(`{"event":"workflow_started","data":{"workflow_id":"w"}}`))
	assert.False(t, difyStreamHasOutput(`{"event":"node_started","data":{"node_type":"llm"}}`))
	assert.False(t, difyStreamHasOutput(`{"event":"message","answer":""}`))
	assert.False(t, difyStreamHasOutput(`{"event":"message_end","metadata":{}}`))
	assert.True(t, difyStreamHasOutput(`{"event":"message","answer":"Hi"}`))
	assert.True(t, difyStreamHasOutput(`{"event":"agent_message","answer":"Hi"}`))
}

func TestDifyStreamHandler_FirstResponseWaitsForOutput(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := relaycommon.GenRelayInfoOpenAI(c, &dto.GeneralOpenAIRequest{Model: "dify"})
	info.IsStream = true
	info.DisablePing = true
	info.ChannelMeta = &relaycommon.ChannelMeta{UpstreamModelName: "dify"}

	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		_, _ = fmt.Fprint(pw, "data: {\"event\":\"workflow_started\",\"data\":{\"workflow_id\":\"w\"}}\n\n")
		_, _ = fmt.Fprint(pw, "data: {\"event\":\"node_started\",\"data\":{\"node_type\":\"llm\"}}\n\n")
		time.Sleep(80 * time.Millisecond)
		_, _ = fmt.Fprint(pw, "data: {\"event\":\"message\",\"answer\":\"Hi\"}\n\n")
		_, _ = fmt.Fprint(pw, "data: {\"event\":\"message_end\",\"metadata\":{\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":1,\"total_tokens\":4}}}\n\n")
	}()

	usage, apiErr := difyStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Body: pr})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.True(t, info.HasSendResponse())
	assert.GreaterOrEqual(t, info.FirstResponseTime.Sub(info.StartTime), 70*time.Millisecond)
}
