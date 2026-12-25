package cohere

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

// eflow 自加（参照上游 b69778632）：Cohere 流首字从“第一行”改为第一个带文本的块。
func TestCohereStreamHandler_FirstResponseWaitsForOutput(t *testing.T) {
	assert.False(t, cohereStreamHasOutput(&CohereResponse{EventType: "stream-start"}))
	assert.False(t, cohereStreamHasOutput(&CohereResponse{IsFinished: true, Text: "x"}))
	assert.True(t, cohereStreamHasOutput(&CohereResponse{EventType: "text-generation", Text: "Hi"}))

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(closeNotifyRecorder{httptest.NewRecorder()})
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := relaycommon.GenRelayInfoOpenAI(c, &dto.GeneralOpenAIRequest{Model: "command-r"})
	info.IsStream = true
	info.ChannelMeta = &relaycommon.ChannelMeta{UpstreamModelName: "command-r"}

	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		_, _ = fmt.Fprint(pw, "{\"is_finished\":false,\"event_type\":\"stream-start\"}\n")
		time.Sleep(80 * time.Millisecond)
		_, _ = fmt.Fprint(pw, "{\"is_finished\":false,\"event_type\":\"text-generation\",\"text\":\"Hi\"}\n")
		_, _ = fmt.Fprint(pw, "{\"is_finished\":true,\"event_type\":\"stream-end\",\"finish_reason\":\"COMPLETE\"}\n")
	}()

	usage, apiErr := cohereStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Body: pr})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.True(t, info.HasSendResponse())
	assert.GreaterOrEqual(t, info.FirstResponseTime.Sub(info.StartTime), 70*time.Millisecond)
}
