package baidu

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

// eflow 自加（参照上游 b69778632）：百度流首字在第一个 result 非空的块记录。
func TestBaiduStreamHasOutput(t *testing.T) {
	assert.False(t, baiduStreamHasOutput(`{"id":"1","result":"","is_end":false}`))
	assert.False(t, baiduStreamHasOutput(`{"id":"1","result":"","is_end":true,"usage":{"total_tokens":5}}`))
	assert.False(t, baiduStreamHasOutput(`oops`))
	assert.True(t, baiduStreamHasOutput(`{"id":"1","result":"你好","is_end":false}`))
}

func TestBaiduStreamHandler_FirstResponseWaitsForOutput(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := relaycommon.GenRelayInfoOpenAI(c, &dto.GeneralOpenAIRequest{Model: "ernie"})
	info.IsStream = true
	info.DisablePing = true
	info.ChannelMeta = &relaycommon.ChannelMeta{UpstreamModelName: "ernie"}

	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		_, _ = fmt.Fprint(pw, "data: {\"id\":\"1\",\"result\":\"\",\"is_end\":false}\n\n")
		time.Sleep(80 * time.Millisecond)
		_, _ = fmt.Fprint(pw, "data: {\"id\":\"1\",\"result\":\"你好\",\"is_end\":true,\"usage\":{\"prompt_tokens\":3,\"total_tokens\":5}}\n\n")
	}()

	apiErr, usage := baiduStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Body: pr})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.True(t, info.HasSendResponse())
	assert.GreaterOrEqual(t, info.FirstResponseTime.Sub(info.StartTime), 70*time.Millisecond)
}
