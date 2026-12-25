package tencent

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// eflow 自加（参照上游 b69778632）：腾讯混元流原来不记首字，现在在第一个内容非空的块记录。
func TestTencentStreamHandler_FirstResponseWaitsForOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := relaycommon.GenRelayInfoOpenAI(c, &dto.GeneralOpenAIRequest{Model: "hunyuan"})
	info.IsStream = true
	info.ChannelMeta = &relaycommon.ChannelMeta{UpstreamModelName: "hunyuan"}

	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		_, _ = fmt.Fprint(pw, "data:{\"Choices\":[{\"Delta\":{\"Role\":\"assistant\",\"Content\":\"\"}}]}\n")
		time.Sleep(80 * time.Millisecond)
		_, _ = fmt.Fprint(pw, "data:{\"Choices\":[{\"Delta\":{\"Content\":\"你好\"}}]}\n")
		_, _ = fmt.Fprint(pw, "data:{\"Choices\":[{\"FinishReason\":\"stop\",\"Delta\":{\"Content\":\"\"}}]}\n")
	}()

	usage, apiErr := tencentStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Body: pr})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.True(t, info.HasSendResponse())
	assert.GreaterOrEqual(t, info.FirstResponseTime.Sub(info.StartTime), 70*time.Millisecond)
}
