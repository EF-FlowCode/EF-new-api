package coze

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// eflow 自加（参照上游 b69778632）：Coze 流原来不记首字，现在在第一个内容非空的 message.delta 记录。
func TestCozeEventRecordsFirstResponseAtFirstContent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := relaycommon.GenRelayInfoOpenAI(c, &dto.GeneralOpenAIRequest{Model: "coze"})
	info.IsStream = true
	info.ChannelMeta = &relaycommon.ChannelMeta{UpstreamModelName: "coze"}
	var text string
	usage := &dto.Usage{}

	handleCozeEvent(c, "conversation.chat.created", `{"id":"chat_1"}`, &text, usage, "id", info)
	handleCozeEvent(c, "conversation.message.delta", `{"id":"m1","role":"assistant","type":"answer","content":""}`, &text, usage, "id", info)
	assert.True(t, info.IsFirstResponsePending(), "空内容不算首字")

	handleCozeEvent(c, "conversation.message.delta", `{"id":"m1","role":"assistant","type":"answer","content":"Hi"}`, &text, usage, "id", info)
	assert.False(t, info.IsFirstResponsePending())
	assert.True(t, info.HasSendResponse())
	assert.Equal(t, "Hi", text)
}
