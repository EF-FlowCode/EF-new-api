package gemini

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
	"eflow.local/new-api/relay/helper"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// eflow 自加（参照上游 b69778632）：Gemini 流首字时间只在第一个带输出的块记录。
func TestHasGeminiStreamOutput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		data string
		want bool
	}{
		{name: "usage only", data: `{"usageMetadata":{"promptTokenCount":10,"totalTokenCount":10},"modelVersion":"gemini-3-pro"}`, want: false},
		{name: "empty text part", data: `{"candidates":[{"content":{"role":"model","parts":[{"text":""}]}}]}`, want: false},
		{name: "thought signature only", data: `{"candidates":[{"content":{"role":"model","parts":[{"thoughtSignature":"abc"}]}}]}`, want: false},
		{name: "finish reason only", data: `{"candidates":[{"content":{"role":"model","parts":[]},"finishReason":"STOP"}]}`, want: false},
		{name: "prompt blocked", data: `{"promptFeedback":{"blockReason":"SAFETY"}}`, want: false},
		{name: "non-json", data: `oops`, want: false},
		{name: "text part", data: `{"candidates":[{"content":{"role":"model","parts":[{"text":"Hi"}]}}]}`, want: true},
		{name: "thought text part", data: `{"candidates":[{"content":{"role":"model","parts":[{"text":"thinking","thought":true}]}}]}`, want: true},
		{name: "function call", data: `{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"get_weather","args":{}}}]}}]}`, want: true},
		{name: "inline data", data: `{"candidates":[{"content":{"role":"model","parts":[{"inlineData":{"mimeType":"image/png","data":"iVBO"}}]}}]}`, want: true},
		{name: "executable code", data: `{"candidates":[{"content":{"role":"model","parts":[{"executableCode":{"language":"PYTHON","code":"print(1)"}}]}}]}`, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, helper.HasGeminiStreamOutput(tc.data))
		})
	}
}

func TestGeminiStreamHandler_FirstResponseTimeWaitsForOutput(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	gin.SetMode(gin.TestMode)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/models/gemini-test:streamGenerateContent", nil)
	info := relaycommon.GenRelayInfoGemini(c, &dto.GeminiChatRequest{})
	info.IsStream = true
	info.DisablePing = true
	info.ChannelMeta = &relaycommon.ChannelMeta{UpstreamModelName: "gemini-test"}

	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		_, _ = fmt.Fprint(pw, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"thoughtSignature\":\"sig\"}]}}]}\n\n")
		time.Sleep(80 * time.Millisecond)
		_, _ = fmt.Fprint(pw, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"hello\"}]}}]}\n\n")
		_, _ = fmt.Fprint(pw, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[]},\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"promptTokenCount\":5,\"candidatesTokenCount\":2,\"totalTokenCount\":7}}\n\n")
	}()

	usage, apiErr := geminiStreamHandler(c, info, &http.Response{Body: pr}, func(string, *dto.GeminiChatResponse) bool { return true })
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.Equal(t, 2, usage.CompletionTokens)
	assert.True(t, info.HasSendResponse())
	assert.GreaterOrEqual(t, info.FirstResponseTime.Sub(info.StartTime), 70*time.Millisecond, "只有 thoughtSignature 的块不算首字")
	assert.Equal(t, 3, info.ReceivedResponseCount)
}
