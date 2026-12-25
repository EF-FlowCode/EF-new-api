package ollama

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// eflow 自加（参照上游 b69778632）：Ollama 流原来不记首字，现在在第一个带内容 / 思考 / 工具调用的帧记录。
func TestOllamaStreamHandler_FirstResponseWaitsForOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := relaycommon.GenRelayInfoOpenAI(c, &dto.GeneralOpenAIRequest{Model: "llama3.1"})
	info.IsStream = true
	info.ChannelMeta = &relaycommon.ChannelMeta{UpstreamModelName: "llama3.1"}

	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		_, _ = fmt.Fprintln(pw, `{"model":"llama3.1","message":{"role":"assistant","content":"","thinking":""},"done":false}`)
		time.Sleep(80 * time.Millisecond)
		_, _ = fmt.Fprintln(pw, `{"model":"llama3.1","message":{"role":"assistant","content":"Hi"},"done":false}`)
		_, _ = fmt.Fprintln(pw, `{"model":"llama3.1","done":true,"done_reason":"stop","prompt_eval_count":2,"eval_count":1}`)
	}()

	usage, apiErr := ollamaStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: pr})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.True(t, info.HasSendResponse())
	assert.GreaterOrEqual(t, info.FirstResponseTime.Sub(info.StartTime), 70*time.Millisecond)
}

func TestOllamaDeltaHasOutput(t *testing.T) {
	toolIndex := 0
	for _, tc := range []struct {
		chunk string
		want  bool
	}{
		{chunk: `{"message":{"role":"assistant","content":""}}`, want: false},
		{chunk: `{"message":{"role":"assistant","content":"","thinking":""}}`, want: false},
		{chunk: `{"message":{"role":"assistant","content":"Hi"}}`, want: true},
		{chunk: `{"message":{"role":"assistant","thinking":"hmm"}}`, want: true},
		{chunk: `{"message":{"role":"assistant","tool_calls":[{"function":{"name":"f","arguments":{}}}]}}`, want: true},
		{chunk: `{"response":"legacy generate text"}`, want: true},
	} {
		var chunk ollamaChatStreamChunk
		require.NoError(t, common.Unmarshal([]byte(tc.chunk), &chunk))
		delta, _ := buildOllamaStreamDelta(&chunk, "id", 1, "m", &toolIndex)
		assert.Equal(t, tc.want, ollamaDeltaHasOutput(&delta), tc.chunk)
	}
	assert.False(t, ollamaDeltaHasOutput(nil))
}
