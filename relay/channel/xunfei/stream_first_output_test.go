package xunfei

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// eflow 自加（参照上游 b69778632）：讯飞星火走 websocket，流式原来不记首字；
// 现在在第一个文本非空的帧记录。这里覆盖判断，转发循环的接线见 xunfeiStreamHandler。
func TestXunfeiResponseHasOutput(t *testing.T) {
	assert.False(t, xunfeiResponseHasOutput(nil))
	var empty XunfeiChatResponse
	assert.False(t, xunfeiResponseHasOutput(&empty))
	var blank XunfeiChatResponse
	blank.Payload.Choices.Text = []XunfeiChatResponseTextItem{{Content: ""}}
	assert.False(t, xunfeiResponseHasOutput(&blank))
	var text XunfeiChatResponse
	text.Payload.Choices.Text = []XunfeiChatResponseTextItem{{Content: "你好"}}
	assert.True(t, xunfeiResponseHasOutput(&text))
}
