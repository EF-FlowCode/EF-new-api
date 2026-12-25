package palm

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

// eflow 自加（参照上游 b69778632）：PaLM 伪流原来不记首字；有文本时那一帧就是首字，没有文本不记。
func TestPalmStreamHandler_RecordsFirstResponseOnlyWithText(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		body string
		want bool
	}{
		{body: `{"candidates":[{"author":"1","content":"Hello"}]}`, want: true},
		{body: `{"candidates":[]}`, want: false},
	} {
		c, _ := gin.CreateTestContext(closeNotifyRecorder{httptest.NewRecorder()})
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		info := relaycommon.GenRelayInfoOpenAI(c, &dto.GeneralOpenAIRequest{Model: "chat-bison"})
		info.IsStream = true

		apiErr, text := palmStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tc.body))})
		require.Nil(t, apiErr)
		assert.Equal(t, tc.want, text != "")
		assert.Equal(t, tc.want, info.HasSendResponse(), tc.body)
	}
}
