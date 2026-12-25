package zhipu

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

// closeNotifyRecorder: gin 的 c.Stream 需要底层 writer 实现 http.CloseNotifier。
type closeNotifyRecorder struct {
	*httptest.ResponseRecorder
}

func (closeNotifyRecorder) CloseNotify() <-chan bool { return make(chan bool) }

// eflow 自加（参照上游 b69778632）：旧版智谱流原来不记首字，现在在第一个非空 data 行记录。
func TestZhipuStreamHandler_RecordsFirstResponseAtFirstText(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(closeNotifyRecorder{httptest.NewRecorder()})
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := relaycommon.GenRelayInfoOpenAI(c, &dto.GeneralOpenAIRequest{Model: "chatglm"})
	info.IsStream = true
	info.ChannelMeta = &relaycommon.ChannelMeta{UpstreamModelName: "chatglm"}

	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		time.Sleep(80 * time.Millisecond)
		_, _ = fmt.Fprint(pw, "data:你好\n")
		_, _ = fmt.Fprint(pw, "meta:{\"request_id\":\"r1\",\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":1,\"total_tokens\":4}}\n")
	}()

	usage, apiErr := zhipuStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Body: pr})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.True(t, info.HasSendResponse())
	assert.GreaterOrEqual(t, info.FirstResponseTime.Sub(info.StartTime), 70*time.Millisecond)
}
